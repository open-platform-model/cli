# Proposal

## Why

The compatibility gate of `opm catalog publish` refuses a member as "domain narrowed" when a leaf holds the same value as the published one and only its text differs. The leaf step of the gate passes a leaf whose emitted text is the same, and sends every other leaf to the subsumption check of CUE. That check cannot prove that a value with string validators (`strings.MinRunes`, `strings.MaxRunes`) accepts an equal copy of itself.

The first-party catalog meets this today. Its move from `opmodel.dev/core@v2` to `opmodel.dev/core@v1` changes one import line in each member, and the gate refuses two members whose name types are the same on both sides. The move cannot release as a stable version with the released cli. Any catalog author meets the same refusal with no core move: a name type that is unified with itself is refused the same way.

## What Changes

- The comparator accepts one more kind of unchanged leaf: a leaf that holds the same plain scalar value on both sides. A plain scalar value has no default, is no error, and has no struct and no list in its kind.
- A leaf with a default, an error, a struct or a list is not judged by this rule. It keeps the verdict that it has today.
- Every real narrowing is still refused. New tests hold the cases that a looser form of the rule would let through: a defaulted option list that loses an option, a changed expression that is not yet complete, and a type that is narrowed inside a branch of a struct disjunction.
- `opm catalog publish` no longer refuses a plain scalar leaf for a move of its schema to another import path with the same types, and no longer refuses a rewrite of such a leaf to an equal value. A leaf that the rule does not cover keeps its verdict under a path move too (see "What stays refused by mistake"). `opm catalog registry check --compat` runs the same comparison and gains the same verdicts.
- The commands affected are `opm catalog publish` and `opm catalog registry check --compat`. The package that changes is `internal/compat`. No flag, no exit code and no message text changes.

## User stories

- As a catalog author, I want the gate to accept a member that I rewrote to the same value, so that a harmless edit does not block my release.
- As a catalog author, I want to move my catalog to another major of the schema that holds the same types, so that the move releases as a stable version.
- As a module author, I want every real narrowing of a published contract to stay refused, so that a module that is compiled against the contract keeps working.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `catalog-compatibility`: two added requirements. A leaf that holds the same plain scalar value on both sides reports nothing. The rule applies to no leaf with a default, an error, a struct or a list. No existing requirement changes.
- `artifact-publishing`: two added requirements. Catalog publish judges a member by its values when its schema moves to another import path, for the leaves that the equal-value rule covers. A leaf that the rule does not cover keeps its verdict when its schema moves. No existing requirement changes.

## Impact

**SemVer: PATCH.** The change repairs a defect, and no flag, exit code or output form changes. Before GA the beta line ships it as the next beta: the merge joins the pending release `1.0.0-beta.14`, whose release pull request is open. The pull request title has the type `fix` and the scope `compat`. No change is breaking: the gate accepts builds that it refused by mistake, and refuses every build that it refused for a real narrowing.

**Files:** `internal/compat/compat.go` (the rule and the comment of the comparison), `internal/compat/compat_test.go` and `internal/publish/compat_test.go` (tests), `docs/site/diagnostics/publish-refusals.md` (the page-spec comment of the compatibility refusal), `openspec/specs/catalog-compatibility/spec.md` and `openspec/specs/artifact-publishing/spec.md` (at the archive). No code file of `internal/publish` changes.

**Place of the fix:** the comparator is owned by the cli. The spec `catalog-compatibility` says so, and the library deleted its copy when the cli took the package over. The rule of the repo guide that the cli relies fully on the library names the kernel, the built platform value, matching and transformer execution. It names no comparison of catalog builds.

**Complexity (Principle VII):** one unexported function of about ten lines, and its tests. The rule is the smallest one that the runnable check found safe. The design says which looser form was tried and why it is not used.

**What stays refused by mistake:** a defaulted leaf that is rewritten to the same value, and the operands of a constraint in another order. A move of the schema to another import path rewrites the text of every leaf that is typed by it, so two kinds of leaf stay refused under a path move with no other change: a leaf with a default whose type is a name type with length validators of the moved schema, and a disjunction with a struct branch that holds such a type. The dry run of the moved first-party catalog shows 0 refused, so it met no such leaf. A comparison that knows the validators would cover these cases. It is outside this change. The shapes that were measured are in `evidence/03-path-move-leaf-shapes/README.md`.

**Release order:** the first-party catalog pins the cli release that carries this change, and then moves. That order is the owner's decision of 2026-12-12.

**Open pull requests:** none touches the comparator package, the publish gate or their tests. The cascade pull request (389) moves pins under `templates/`, the controller pin and fixture modules. Nine Dependabot pull requests move Go modules and actions. This change does not merge, close or edit them. No other OpenSpec change is active in the repo. The list is in `evidence/02-open-work/README.md`.

## Enhancement

None.
