# Build report

Base: main

The local `main` was behind `origin/main` during the build, so every range and every base check used
`origin/main` (`0fec74fc`). The working branch was one commit behind it at the start and at the end:
`0fec74fc` moves the controller module pin, the catalog pin and fixture pins, and touches no file of
this change. The build merged nothing into the branch.

## Slices

| Slice | Tests commit | Code commit |
| --- | --- | --- |
| S1: The equal-value rule, at the comparator and at the gate | `ab002f8f` test(compat): cover the equal-value rule at the comparator and the gate | `6702d456` fix(compat): accept a leaf that holds the same value on both sides |

Docs commit: `19aeeba8` docs(site): say which unchanged leaves the publish gate accepts.

No test correction commit and no fix slice was made. The build pushed nothing.

## What the checks printed

- Red check, on the unchanged code: seven new tests failed, each on an assertion of its scenario.
  `TestCheck/name_type_unified_with_itself_is_silent` and
  `TestCheck/length_bound_written_twice_is_silent` expected no violation and got `domain narrowed` at
  `n`. `TestGateCompat_SchemaMovedToAnotherImportPathPasses` and
  `TestGateCompat_NameTypeUnifiedWithItselfPasses` failed on the GO of the plan.
  `TestGateCompat_RemovedOptionBesideSchemaMoveRefused`,
  `TestGateCompat_TighterPatternBesideSchemaMoveRefused` and
  `TestGateCompat_DefaultMadeConcreteBesideSchemaMoveRefused` failed because the refusal also named
  the leaves that did not change, with the error text of the real catalog
  (`does not satisfy strings.MinRunes(1)`). Every other test of the two packages passed.
- With the code: `go test ./internal/compat/... ./internal/publish/... -count=1` printed `ok` for
  both packages.
- The test lock against the tests commit: no test file differed.
- `openspec instructions apply`: 4 of 4 tasks done.

## Guard tests

Thirteen new rows of `TestCheck` are guard tests: they pass before the code, by design, because their
scenario says that a verdict of today stays.

| Guard test (row of `TestCheck`) | Scenario that it guards |
| --- | --- |
| same operands in another order keep their verdict | The same operands in another order keep their verdict |
| defaulted option list that loses an option is still reported | A defaulted option list that loses an option is still reported |
| defaulted string that becomes an option list is still reported | the same scenario, its second case |
| defaulted integer that gains a bound is still reported | the same scenario, its third case |
| default made concrete is still reported | A default made concrete is still reported |
| changed interpolation that is not yet complete is still reported | A changed expression that is not yet complete is still reported |
| changed arithmetic that is not yet complete is still reported | the same scenario, its second case |
| pattern type narrowed in a struct disjunction branch is still reported | A type narrowed inside a branch of a struct disjunction is still reported |
| optional field type narrowed in a struct disjunction branch is still reported | the same scenario, its second case |
| second pattern on a string constraint is still reported | A real narrowing of a plain scalar is still reported |
| lower length bound is still reported | the same scenario, its second case |
| option dropped from a list with no default is still reported | the same scenario, its third case |
| defaulted leaf rewritten to the same value keeps its verdict | A defaulted leaf rewritten to the same value keeps its verdict |

In the three gate tests of a refusal beside the path move, the part "refused with its own kind at its
own path" also passes before the code. The part "names no path of an unchanged leaf" is the red part.

The test writer ran a break check on the guards, each break for one run and then restored:

- With the looser rule of the evidence (`first-rule.diff`), eight guards failed with no violation
  reported: the three defaulted option list rows, the two rows of an expression that is not yet
  complete, the two struct disjunction rows and the defaulted leaf rewritten to the same value.
- With the strict rule and its condition on a default removed, "default made concrete is still
  reported" failed at the comparator and at the gate (`domain narrowed` was lost), and so did the
  defaulted rows.
- With the condition on a struct or a list removed, the two struct disjunction rows failed.
- The two rows of an expression that is not yet complete failed only when both the error condition
  and the kind check were removed. The error condition alone is covered twice.
- Four guards failed under no break that the test writer tried: the operands in another order, the
  second pattern, the lower length bound and the option dropped from a list with no default. They
  protect against a rule that uses a looser comparison than CUE's value equality.

## The base failure, and the changed form of the test command

`task test` fails on the unchanged tree in one integration program,
`tests/integration/apply-staging/main.go`:
`FAIL: cleanup: StagingTest/sample in opm-staging-test: kind "StagingTest" of opmodel.dev/v1alpha1 is not served by the cluster`.
The same program failed with the same line on a clean worktree of `origin/main` (`0fec74fc`), so it
is a base failure and not a failure of this change. Its home is the issue open-platform-model/cli#402.

The owner's standing word for the cli, given in the Plannotator Inbox on 2026-12-12, is to run the
tests without that one program. So the build ran the test command in this changed form at every
step: `task test:unit`, then each program of `task test:integration` except `apply-staging` with
`go run`, in the order of the Taskfile, then `task test:e2e`. Every later verify runs it in the same
form.

Each run of the changed form, and what it showed:

| Run | Result |
| --- | --- |
| Before the first slice, on the plan head | every part exit 0; e2e `ok` in 156.8 s |
| At the code commit of S1 | every part exit 0; the e2e result came from the Go test cache |
| After the docs commit | every part exit 0; e2e `ok` in 143.2 s, not cached |

One difference from the exact form, in the first two runs: the helper script exported
`OPM_REGISTRY`, with the default value of the Taskfile, to the e2e part too. `task test` sets it only
for the integration programs. The run after the docs commit set it only for the integration
programs.

Because the e2e result at the code commit came from the cache, it did not show the new code. So the
build ran the e2e tests once more on that code with no cache
(`go test ./tests/e2e/... -v -timeout 25m -count=1`): `ok` in 141.8 s, 54 tests passed, none
skipped.

The cluster programs ran on the shared kind cluster `opm-dev`. No registry was started, and nothing
was published.

## Assumptions of the writers

- Where do the new rows of `TestCheck` go? In one block, before the rows on open lists, and not one
  by one beside each row that they extend. Each row runs by its name.
- How does a gate test read "names no path of an unchanged leaf"? As the absence of `#nameConstraint`
  and `spec.name` in the detail text of the refusal.
- What does "the plan is a GO" assert? `Go()`, four members compared and none refused, as the
  existing test of a clean history does.
- Does a scenario that says "still reports `domain narrowed`" allow other violations at that path?
  The rows pin the exact list of today.
- Which names does the code use? The names that the design proposes, `leafEqual` and `plainScalar`.
- Where does the rule stand in the comment of `Check`? As a fourth entry of its list. The lead-in of
  the list no longer counts the rules, and says that the first three were measured on the catalog
  incident.
- Is a page-spec comment under `docs/site/` a doc? Yes: it drives a public page.

## Docs pass

The plan named no doc. The docs writer found one page that named `domain narrowed` with no word on
the leaves that the gate accepts: `docs/site/diagnostics/publish-refusals.md`, the section "The
catalog would break a published contract". Its page-spec comment now says what is not refused (a
member whose schema moves to another import path with the same types, and a plain constraint
rewritten to an equal form) and that a leaf that is still refused with no change in meaning is fixed
by writing it in its old form. `task docs:bundle:check` printed `opm-docs check: cli OK (21 pages)`.

## Second rounds of a writer

- Code: the first code writer left the lead-in "Three rules" above a list of four, and reported it.
  A second code writer corrected the lead-in and made the fourth entry name all three conditions. It
  changed comments only.
- Docs: the first text of the docs writer said that a constraint rewritten to the same value is not
  refused. That is false for operands in another order and for a leaf with a default. A second docs
  writer rewrote it before the docs commit.

## Bugs, disputed tests, failed checks, stops

- Bugs fixed: none. Bugs left: none. Leads: none.
- Disputed tests: none.
- Failed checks: none. The red check, the test lock, the test command in its changed form and the
  check command passed at their first run.
- Checkout failures: none.
- Stops: none.

One thing a writer did outside its brief: the test writer deleted the untracked, empty file
`.ledger.lock` in the change folder. The ledger tool makes that file again at its next write.

## Owner answers that hold for this build

The owner answered on 2026-12-13 in the Plannotator Inbox that the four build answers of stage 1 hold
for every remaining change of the V1 road: a branch commit whose scope the repo guide does not list
is kept, a branch commit with no scope is kept, one more fix round is allowed when only text findings
are left, and the session fixes text findings that are left after that round and sends the result
for review. The build met none of the four cases. They hold for the verify of this change.

Project rules: i2c.yaml repo.rules.commit, i2c.yaml repo.rules.release, AGENTS.md ## Text rules

Check command: task check:commit, exit 0 at the code commit and at the docs commit; not run, tests commit, at the tests commit

### Answers

- Answer: base | 0fec74fcde8de628a54093474cb22b448ea115f4 | changed | tests/integration/apply-staging, kind StagingTest of opmodel.dev/v1alpha1 is not served by the cluster, run as task test:unit, then each program of task test:integration except apply-staging with go run, then task test:e2e | 2026-12-13T09:49Z

## Fix round

The round after the first verify pass of 2026-12-13. Base: main, compared against `origin/main`
(`0fec74fc`), as in the build.

### Findings, routes and outcomes

| Finding of verify | Route | Outcome |
| --- | --- | --- |
| The requirement on a move of the schema to another import path, and the proposal, said that the move alone always passes. A leaf with a default whose type comes from the moved schema is still refused. | Owner, then Test first | The owner chose to narrow the text. The delta spec, the proposal and the design now name the leaves that the rule covers. A new requirement and its scenario pin the verdict of the defaulted leaf, and a guard test holds it. The code of the rule did not change. |
| The docs sentence that the build added said that a member whose schema moves to another import path is not refused, and gave a remedy that cannot apply to a path move. | Fix (text) | The page-spec comment in `docs/site/diagnostics/publish-refusals.md` now names the leaves that pass, the leaves that stay refused and can be written in their old form, and the leaves that stay refused after a path move with no rewrite that helps. |
| Suggestion: the Docs section of the design and the Files line of the proposal did not name the docs page that the build changed. | Text of the plan | Both name the page now. |

The two leads of verify stay leads: the repeated left side of five new rows of `TestCheck`, and the
check on `spec.name` as a part of the refusal text in the gate tests.

### The question to the owner, and the answer

Asked in the Plannotator Inbox on 2026-12-13: "One case is still refused by mistake, and the plan's
text says it passes. Which gives way, the text or the rule?" The two options: narrow the text, or
widen the rule to leaves with a default. The owner's answer, word for word: "Narrow the text: the
requirement, the proposal and the docs name the leaves that the rule covers, and a test pins that
this case is still refused".

The answer overturns no decision of the ledger: the strict rule stands as decided. So the ledger and
`decisions.md` did not change. No record line was written in this round: the answer is about no
commit and no base failure.

### What the plan says now

- `specs/artifact-publishing/spec.md`: the requirement on the path move is limited to a leaf that the
  equal-value rule covers. A second requirement, "A leaf that the equal-value rule does not cover
  keeps its verdict when its schema moves", holds the new scenario "A defaulted leaf typed by the
  moved schema is still refused". The text is split in two requirements because the strict check of
  OpenSpec refuses a requirement text of more than 500 characters.
- `proposal.md`: the line on the path move, the capability line, the Files line and "What stays
  refused by mistake".
- `design.md`: the non-goal, one more risk, the seam map row and the interface sheet of the gate
  verdict, the Docs section, and the Delivers line of the slice.
- `tasks.md`: the task of the gate tests names the new scenario.
- `evidence/03-path-move-leaf-shapes/`: the measured verdict of 22 leaf shapes under a path move, on
  the code of the change and on the code before the fix.

`openspec validate compat-gate-equal-leaves --strict` printed that the change is valid.

### The leaf shapes that were measured

Each shape is one extra field in both builds, typed by a name type with length validators of the
moved schema. The only change between the builds is the import path.

- Pass: a plain leaf, an optional field, a required field, the type with one more constraint, the
  type in a disjunction with `int` or with `null`, a field of a nested struct, a struct with a
  pattern, an open list, a closed list, a list with a default, and a disjunction with a list branch.
- Still refused as `domain narrowed`: a leaf with a default (as a field, as an optional field, as a
  field of a nested struct, as an element of a closed list, and with the moved type as the default
  branch, where `default changed` is reported too), and a disjunction with a struct branch (with a
  field, an optional field or a pattern of the moved type).

The code before the fix reported every one of the refused shapes too, so the fix made none worse.
The disjunction with a struct branch has no scenario and no test: it was measured only. One type was
tried. A moved type with no builtin validator was not tried.

### Commits of the round

- `e9b30e6b` test(compat): pin the defaulted leaf that stays refused on a path move. It carries the
  trailer `Tests-For: verify`, the new gate test and the edits of the plan.
- `51062a2d` docs(site): name the leaves that a path move still refuses.

### What the checks printed

- The new test `TestGateCompat_DefaultedLeafTypedByMovedSchemaStillRefused` is a guard test: it
  passes on the code as it is, by design. Break check: with the condition on a default removed from
  `plainScalar` for one run, it failed on its first assertion ("Should be false": the plan was a GO).
  The file was restored, and the test passed again.
- `go test ./internal/compat/... ./internal/publish/... -count=1`: `ok` for both packages.
- The test-file check against `e9b30e6b`: no test file differed.
- The test command in its changed form, after the text fix: every part exit 0. The e2e result came
  from the Go test cache; the production code is the code of the run after the docs commit, where
  e2e ran with no cache.
- `task docs:bundle:check`: `opm-docs check: cli OK (21 pages)`. `task cite-lint`: 0 findings.

Project rules: i2c.yaml repo.rules.commit, i2c.yaml repo.rules.release, AGENTS.md ## Text rules

Check command: task check:commit, exit 0 at the commit of the text fix; not run, tests commit, at the tests commit of the round (it ran by hand before that commit and exited 0)

## Fix round

The second round, after the second verify pass of 2026-12-13. That pass held one finding, and it is
about text in a doc. The owner's answer for the changes of the V1 road allows one more fix round
with no question when only text findings are left (Plannotator Inbox, 2026-12-12, "Is a second fix
round allowed without asking, when all that is left is wrong text?": "Yes, in all seven changes";
on 2026-12-13 the owner answered that this holds for every remaining change of the V1 road). This
round is that one extra round.

### The finding and its fix

| Finding of verify | Route | Outcome |
| --- | --- | --- |
| `docs/site/diagnostics/publish-refusals.md`, the page-spec comment of "The catalog would break a published contract": the sentence "Not refused: ... a leaf with no default rewritten to an equal form, such as a type unified with itself" claims too much. A disjunction with a struct branch whose field type is unified with itself, and an expression that is not yet complete that is rewritten to the same value, have no default and are still reported. | Fix (text) | The comment now limits "not refused" to a plain scalar leaf (no default, no struct or list branch, not an expression that is not yet complete) that is equal by CUE's value equality. It says that every other leaf whose text changed can still be refused although its meaning did not change, with the measured cases, and that the author writes such a leaf in its old form. The sentence on the move of the import path stays, worded for the name type with length validators. |

The suggestion of that pass stays open, for the owner: one row of `decisions.md` (the test seam of the
gate verdict) still says that the tests catch "that the path move alone passes". The ledger tool
prints that file, and the first fix round left the ledger as it is, because the owner's answer
overturned no decision. The row describes what the gate tests catch on their fixture, which holds
two plain leaves.

The three leads of that pass stay leads: the repeated text in the new rows of `TestCheck`, the copy
of the registry setup in the new gate test, and the check on `spec.name` as a part of the refusal
text.

### Commit of the round

- `3be31ea8` docs(site): limit the accepted rewrites to plain scalar leaves. Text only.

### What the checks printed

- The test-file check against `75f38bad`: no test file differed.
- The test command in its changed form: every part exit 0; e2e `ok` in 155.7 s, not cached.
- `task docs:bundle:check`: `opm-docs check: cli OK (21 pages)`. `task cite-lint`: 0 findings.

Project rules: i2c.yaml repo.rules.commit, i2c.yaml repo.rules.release, AGENTS.md ## Text rules

Check command: task check:commit, exit 0 at the commit of the text fix
