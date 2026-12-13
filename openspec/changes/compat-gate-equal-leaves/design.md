# Design

## Context

See `proposal.md` for the motivation. The state of `main` that shapes the design:

- The gate compares each beta and GA member of a catalog with the newest published build that holds it. The comparison has two layers. First a fast path in `internal/publish`: a member whose emitted text is the same apart from the provenance fields is not compared further. Then the walk of `internal/compat`, field by field.
- At a leaf the walk has two steps. A leaf whose emitted text is the same on both sides reports nothing. Every other leaf goes to a forward subsumption (`next.Subsume(prev, cue.Schema(), cue.Raw())`), and a failure is reported as `domain narrowed`.
- The subsumption of CUE cannot prove that a value with the builtin validators `strings.MinRunes` and `strings.MaxRunes` accepts an equal copy of itself. The source already records the same weakness for `matchN` and for a pending comprehension. So the text compare is what keeps an unchanged validator leaf silent.
- The emitted text of a leaf that refers to an imported definition holds the import line. A move of the schema to another import path changes that line, so the text differs and the leaf reaches the subsumption. The fast path misses for the same reason, for every member.
- The comparator files of `internal/compat` are the same on `main` as at the tag `v1.0.0-beta.13`, where the defect was first seen.
- The spec `catalog-compatibility` says that the comparison walk is owned by the cli. The library deleted its copy when the cli took the package over. `.golangci.yml` excludes the package from six linters so that its files stay comparable with their history.
- The gate tests of `internal/publish` push real builds into an in-process registry and run the whole pipeline on the next build. One existing test pushes a build that has a dependency.

## Goals / Non-Goals

**Goals:**

- A leaf that holds the same plain value on both sides is silent, whatever its text.
- No change that the gate refuses today for a real narrowing passes after the change.
- The case that blocks the catalog, the same schema under another import path, is held by a test that needs no network.

**Non-Goals:**

- A leaf comparison that knows the validators. It would also accept the operands of a constraint in another order and a defaulted leaf that is rewritten to the same value, by hand or by a move of the import path, and it could find the narrowings that the subsumption misses. It needs a design of its own.
- The fast path of the gate. It stays the plain text compare.
- A dependency that narrows a type behind an unchanged import path. The gate reads a reference to an imported definition as the reference, so the text of the member is unchanged and the build passes, before and after this change. The repair is a scope decision of its own.
- The wording "via the library comparator" in the spec `artifact-publishing`, which predates the move of the comparator to the cli.

## Research & Decisions

The decisions stand in `decisions.md`. This section holds what the research found.

### The two forms of the rule

**Context**: The plan started from the rule "the two values are equal, and both have a default or neither has one". Whether that rule is safe depends on how the value equality of CUE answers for values that are not concrete.
**Explored**: Both forms of the rule on 52 pairs of leaves at the comparator, at the gate with a fixture catalog, and on the real moved catalog in a dry run; the source of the equality in the pinned CUE version: `evidence/01-leaf-equal-check/README.md`.
**Finding**: The first form is not safe. The value equality compares only the defaults of two defaulted values, ignores optional fields and patterns, and holds all errors for equal. With the first form the gate accepts eleven real changes that it refuses today, among them a defaulted option list that loses an option (`*"a" | "b" | "c"` to `*"a" | "b"`), a type that is narrowed inside a branch of a struct disjunction, and every changed expression that is not yet complete. Every existing test of the two packages passes with it, so no test of today would have shown the hole.

The strict form (no error, no default, no struct and no list in the kind, on both sides) turns exactly two refusals of today into an accept, and both are harmless: a name type unified with itself, and a length bound written twice. Every real change of the 52 pairs stays refused. The real moved catalog goes from `36 compared, 2 refused` to `36 compared, 0 refused`.

### The import path case as a test

**Context**: The case needs two builds of one member that are typed against two import paths. The tests of the comparator compile strings.
**Explored**: A compiled string with an import of a module, and a fixture at the gate: `evidence/01-leaf-equal-check/README.md`.
**Finding**: A compiled string cannot import a module. At the gate the case stands with the means that the gate tests already have: two schema modules with the same name type under two module paths and a predecessor catalog are pushed into the in-process registry, and the whole pipeline runs on the next build. On the unchanged code that fixture is refused at two leaves with the same error text as the real catalog (`does not satisfy strings.MinRunes(1)`).

### What the equality of CUE promises

**Context**: The rule rests on `Value.Equals`.
**Explored**: The documentation and the source of the function in CUE `v0.17.1`: `evidence/01-leaf-equal-check/README.md`.
**Finding**: The documentation calls the result undefined for incomplete values. The source compares basic types, bounds, builtin validators with their arguments, conjunctions and disjunctions structurally, operand by operand in their order. The rule uses the function only where the check showed that answer to be sound, and the table tests hold both directions: the equal forms that must pass, and the changes that must stay reported. A CUE version that answers another way fails one of those tests. In the cli the CUE version moves only with a library release.

## Decisions

The decisions of this change stand in `decisions.md`.

## The form in code

The command lines do not change: `opm catalog publish [path] [--dry-run] [--version <version>]` and `opm catalog registry check <path@version> --compat`. No flag is added. The exit codes keep their meaning: 0 for a published build or a dry run that is a GO, 2 for a refusal, 3 for a failed registry operation.

The flow of one member through the gate, with the new step marked:

```text
member of the tree + newest published member of that name and apiVersion
  |
  v
fast path: same text apart from provenance?  -- yes --> not compared further
  | no
  v
walk, field by field
  |
  v
leaf: same emitted text?                     -- yes --> silent
  | no
  v
leaf: same plain scalar value?   (new)       -- yes --> silent
  | no
  v
forward subsumption                          -- fails --> "domain narrowed"
```

The rule is one unexported function beside the function that compares the text, called after it in the leaf step of the walk. `Check` and `CheckAtLevel` keep their signatures. In Go, as the check ran it:

```go
// in walk, the leaf step
if leafIdentical(prev, next) || leafEqual(prev, next) {
	return acc
}

// leafEqual reports whether two leaves hold the same value although their
// emitted syntax differs. It answers only for a plain scalar on both sides;
// for every other leaf it reports false and the subsume decides.
func leafEqual(prev, next cue.Value) bool {
	return plainScalar(prev) && plainScalar(next) && prev.Equals(next)
}

// plainScalar reports whether cue's Equals is a sound "same value" answer
// for v: no error, no default, and no struct or list in its kind.
func plainScalar(v cue.Value) bool {
	if v.Err() != nil {
		return false
	}
	if _, has := v.Default(); has {
		return false
	}
	k := v.IncompleteKind()
	return k != cue.BottomKind && k&(cue.StructKind|cue.ListKind) == 0
}
```

Each of the three conditions MUST stay, and each has a scenario that fails without it:

- No default: the equality compares only the defaults of two defaulted values.
- No error: the equality holds all errors for equal, and an expression that is not yet complete is an error.
- No struct and no list in the kind: the equality ignores optional fields and patterns, and the element type of an open list.

The names of the two functions are a proposal. The comment of each MUST say why its condition exists.

The comment of `Check` lists the rules that keep the walk from reporting a change that is none. The new rule joins that list.

### Error handling

The change adds no error and no new kind of violation. The rule only removes reports: a leaf that it accepts adds nothing to the result of `Check`. A leaf that it does not accept takes the path of today, with the same `domain narrowed` text. The error channel of `CheckAtLevel` is untouched.

### Output

A build that was refused by mistake now prints the plan of a GO. The gate line in the dry run of the real moved catalog, before, where the plan ends with the line of a refusal:

```text
  compat gate     36 compared, 2 refused, 8 alpha-exempt, 0 prerelease-exempt, 0 new
```

and with the rule, where the plan ends with the line of a GO:

```text
  compat gate     36 compared, 0 refused, 8 alpha-exempt, 0 prerelease-exempt, 0 new
```

A real narrowing prints the refusal that it prints today, with only its own paths:

```text
  example.com/catalogs/demo would break a contract it already published
    #ThingResource  v1beta1  compared against example.com/catalogs/demo@1.0.0

      spec.type  domain narrowed (value not an instance)
```

## Risks / Trade-offs

- [A later CUE version answers `Equals` another way for a constraint] → The table tests hold the equal forms that must pass and the changes that must stay reported. A new answer fails a test at the bump of the CUE version, which reaches the cli only with a library release.
- [A class of real change that the 52 pairs do not hold is equal for CUE and passes] → The rule is limited to the kinds where the source of the equality compares the whole value: basic types, bounds, validators, and conjunctions and disjunctions of them. Every leaf outside those kinds takes the path of today.
- [Two harmless rewrites are still refused: a defaulted leaf rewritten to the same value, and the operands of a constraint in another order] → Each has a scenario that pins the verdict of today, so a later comparison that knows the validators changes them on purpose. An author who meets one writes the leaf in its old form.
- [A move of the import path with no other change is still refused for two kinds of leaf that are typed by a name type with length validators of the moved schema: a leaf with a default, and a disjunction with a struct branch] → The move changes the emitted text of the leaf, the rule does not cover the leaf, and the subsumption cannot prove the validators equal. The verify of the build found the case, and the owner chose to narrow the text of the plan and not to widen the rule. The defaulted leaf has a scenario that pins its verdict; the disjunction with a struct branch was measured and has no scenario. No rewrite of the leaf helps, because the old form names the old import path: such a member passes only while it stays typed against the old import path, or with a later comparison that knows the validators. The dry run of the moved first-party catalog shows 0 refused. The shapes that were measured are in `evidence/03-path-move-leaf-shapes/README.md`.
- [The real first-party catalog is in no test] → The fixture reproduces the refusal with the same error text. The real case was run once by hand against the rule (`evidence/01-leaf-equal-check/README.md`), and the dry run of the catalog with the released cli shows it again before the catalog releases.
- [A dependency narrows a type behind an unchanged import path and the gate accepts the build] → The gap is the same before and after this change. Where the import path moves, the new rule compares the values, so it does not widen the gap.
- [`task test` also runs the integration and the end-to-end programs, which need the kind cluster, and one integration program fails on `main` (issue 402 of the cli repo)] → The change touches no cluster code. The build treats a failure that `main` has too by its own rule.
- [The comparator files no longer match their history in the library byte for byte] → They stopped matching when the repair of unauthored defaults landed. The linter exclusions of the package stay as they are.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| The equal-value rule | `compat.Check`, on pairs of definitions that are compiled from strings in one CUE context | Which leaf pairs report nothing; that every real change of the table is still reported; each case where the rule does not apply | Values that two module builds load; the fast path of the gate | None |
| The gate verdict | `publish.Run` on a catalog tree, with a predecessor build and two schema modules pushed into the in-process registry | That the move of the schema to another import path passes for plain scalar leaves; that a rewrite of such a leaf to an equal value passes; that a real narrowing beside the path move is refused with only its own path; that a defaulted leaf typed by the moved schema is still refused | The command line with its exit code; `opm catalog registry check --compat`, which runs the same comparison; the real catalog and the public registry | The registry: the in-process registry of the gate tests |
| The real first-party catalog | Not proven by a test | Nothing | That the moved first-party catalog passes the gate: a test of it needs the network and a checkout of another repo, and the real-tree test of the package skips without them. A dry run by hand shows 0 refused (`evidence/01-leaf-equal-check/README.md`), and the dry run of the catalog with the released cli shows it again | The public registry, read by a dry run |

## Interface sheet

Settled at Program design.

### The equal-value rule

- **Names:** `compat.Check(prev, next cue.Value) []Violation` and `compat.CheckAtLevel(apiVersion string, prev, next cue.Value) ([]Violation, error)`. The kinds of a violation: `domain narrowed`, `default removed`, `default changed`, and the three kinds of the field rules.
- **What a caller must know:**
  - Both values come from one CUE context.
  - Result: a leaf that holds the same plain scalar value on both sides adds no violation, whatever its text.
  - Result: a leaf with a default, an error, a struct or a list on either side gets the verdict of today: `domain narrowed` with the subsumption text of CUE, and the kinds of the default rule.
  - The same operands of a constraint in another order are not the same value for the rule.
  - The change adds no error.
- **What it hides:** the order of the leaf steps, the conditions of a plain scalar, and the function of CUE that compares the two values.

### The gate verdict

- **Names:** `publish.Run(ctx, Options) (*Plan, error)` with `Options.Kind` set to a catalog; on the plan, `Go()`, `CatalogGates.CompatCompared`, `CatalogGates.CompatRefused` and `Refusals`, each with its headline and its details. On the command line: `opm catalog publish [path] [--dry-run] [--version <version>]`, exit code 0 for a GO and 2 for a refusal.
- **What a caller must know:**
  - The gate compares a member with the newest published build that holds its name at its apiVersion. The registry must hold that build and every module that it depends on.
  - Result: a build whose only change is the import path of a schema with the same types is a GO, with every member compared and none refused, when each leaf that the move changes is a plain scalar leaf.
  - Result: a leaf that the rule does not cover keeps the verdict of today under a path move. A leaf with a default whose type is a name type with length validators of the moved schema is refused as `domain narrowed`.
  - Result: a build that rewrites a plain scalar leaf to an equal value is a GO.
  - Result: a build with a real narrowing is refused. The details of the refusal name the member, the build it was compared with, and one line for each path that narrowed. A leaf that did not change has no line.
  - The change adds no error.
- **What it hides:** the fast path, the walk and its leaf steps, and the load of the published build.

## Libraries

Settled at Program design.

none

## Docs

Settled at Slices and tests.

### New

none

### Changed

- `docs/site/diagnostics/publish-refusals.md`: the page-spec comment of the section "The catalog would break a published contract" names the leaves that the gate accepts although their text differs, and the leaves that stay refused. The plan named no doc; the docs pass of the build found this page.

### Retired

none

### Removed

none

## Slices

### S1: The equal-value rule, at the comparator and at the gate

Delivers: A name type unified with itself is silent; A length bound written twice is silent; The same operands in another order keep their verdict; A defaulted option list that loses an option is still reported; A default made concrete is still reported; A changed expression that is not yet complete is still reported; A type narrowed inside a branch of a struct disjunction is still reported; A real narrowing of a plain scalar is still reported; A defaulted leaf rewritten to the same value keeps its verdict; The same schema under another import path passes; A name type unified with itself passes; A removed option beside the path move is refused; A tighter pattern beside the path move is refused; A default made concrete beside the path move is refused; A defaulted leaf typed by the moved schema is still refused
Seam: The equal-value rule; The gate verdict
May affect: `internal/compat/compat_test.go`, `internal/publish/compat_test.go`, `internal/publish/check_test.go`, `internal/publish/realtree_test.go`
Depends on: none
Done when: `task test:unit` passes with the new table rows and the new gate tests in it.
Evidence: `evidence/01-leaf-equal-check/README.md` (outside tool: how the value equality and the subsumption of CUE answer for 52 pairs of leaves; the two forms of the rule at the comparator, at the gate and on the real moved catalog)
