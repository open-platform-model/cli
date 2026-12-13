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
