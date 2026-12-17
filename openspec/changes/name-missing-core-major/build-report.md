# Build report: name-missing-core-major

Base: main

The fresh-base check printed `FRESH`: the branch starts at `origin/main` (`634a65a6`).

## Slices and commits

| Slice | Commit | Title | Role |
| --- | --- | --- | --- |
| S1 | `590f2ec9` | `test(cmd): cover the print of a module with no core at major 1` | tests commit |
| S1 | `7ffb1917` | `fix(cmd): name the missing core major of a module in its render error` | code commit |
| S2 | `580650a5` | `test(modref): cover a release that lists core at several majors` | tests commit |
| S2 | `e9467668` | `test(instance): expect the core refusal of today word for word` | tests commit (correction after a disputed test) |
| S2 | `0b62bcfb` | `fix(modref): count a release as built on each core major it lists` | code commit |
| docs | `0a1e51e8` | `docs(glossary): count a release on each core major that it lists` | docs commit |

The run of slice 1 changed no doc. The resumed run of slice 2 made one docs commit, `0a1e51e8`.

Slice 1 was built in the first run, which this report describes up to the section "Resumed run: slice S2". The plan commit `8c67ba0b` (`Refine-Of: S1`) added slice 2, and the plan gate of the added part was recorded in `e64ceef6`.

## Before the first slice

- The plan gate was recorded before this build (`2f14cb62`, outcome `reviewed`, result `approve`), and the draft pull request open-platform-model/cli#428 was open. The build recorded no gate and pushed nothing.
- Claims: `claims check` exited 0 and listed no claim.
- The base checks on the plan head: `task check:commit` exit 0 (`Totals: 70 passed, 0 failed`); `task test:unit` exit 0 (34 packages ok); the e2e suite exit 0 (48 passed, 6 skipped).

## Slice S1: the module commands name the missing core major

- Test writer. `TestPrintValidationError_ModuleCoreMissingPrintsTheLibraryMessage` in `internal/workflow/render/validation_test.go` makes a `*liberrors.ModuleCoreMissingError` with `Listed` set to `opmodel.dev/core@v2` and a CUE conflict error with positions in `instance.cue` as its `Err`, wraps it once, and expects `render failed`, the whole message of the error, the listed core path, no count of issues and an empty details stream. `TestFromModule_NoCoreDependencyIsRefusedWithTheLibraryMessage` in `internal/workflow/render/module_test.go` writes a module with no dependency into a temporary folder and calls `FromModule` with the unreachable registry address of `cuemodtest`. It expects a nil result, an exit error with code 2 that is marked as printed, the typed error in the chain, and one error line that holds `render failed: ` and the message of the typed error. No stub, no guard test.
- Red check. Both tests failed on assertions of their scenarios: the log stream held `ERRO render failed: 1 issue` and not the message of the library, and the details stream held the grouped block (`conflicting values 2 and 1` with two positions; `import failed` with `instance.cue:4:2`).
- Code writer. `printValidationError` in `internal/workflow/render/validation.go` gains the case of `*liberrors.ModuleCoreMissingError`, after the older-core case, with `errors.As`. It prints `render failed: ` and the message of the typed error on one error line. The doc comment names the case. `references/render-path.md` gains one item in the section on skew and the core floor.
- Test lock against `590f2ec9`: no test file differs.
- At the code commit (session): `task test:unit` exit 0 (34 packages ok); the e2e suite exit 0 (48 passed, 6 skipped, the same skips as on the base); `task check:commit` exit 0 (`0 issues.`, `Totals: 70 passed, 0 failed`).
- Task 1.6 (code writer): `task fmt:check`, `task vet`, `task lint` (`0 issues.`), `task cite-lint`, `task openspec:check` (70 passed) and `task docs:bundle:check`, each exit 0.

## Task 1.5: the compare of the print

The session built `opm` from the working tree of the code commit and ran `opm module build nocore` on a copy of `evidence/01-print-after-fix/no-core-module/`, with `HOME` on an empty folder and `OPM_CONFIG` and `KUBECONFIG` unset. Exit code 2. The output, with the scratch folder written as `<scratch>`:

```text
INFO Building synthetic instance "no-core-debug" for module "no_core"
ERRO render failed: module example.com/modules/no_core@v0 lists no opmodel.dev/core@v1 in its dependencies, and the kernel makes an instance on opmodel.dev/core@v1: pin a release of a catalog that is built on opmodel.dev/core@v1, or add opmodel.dev/core@v1 to the dependencies of the module: instance synthesis: loading instance package from <scratch>/nocore (./opm-synth-instance): import failed: <scratch>/nocore/opm-synth-instance/instance.cue:4:2: cannot find package "opmodel.dev/core@v1": cannot find module providing package opmodel.dev/core@v1
```

The clock time at the start of each line is left out. The error line is the line of `after.txt` for that module. The code writer's own run gave the same line.

## Assumptions of the writers

- Which CUE error carries a position for the print test? A conflict error from `CompileString("a: 1\na: 2", cue.Filename("instance.cue"))`, so the grouped form would take it without the new case.
- How is "one error line" counted? The lines of the log stream that hold `ERRO` or `render failed`. The grouped details of the old form go to the details stream, which the module test does not read.
- What does "no count of issues" mean? The log stream holds no word `issue`.
- Does the module file of the test need `apiVersion`? The test writer added `apiVersion: "opmodel.dev/core@v1"` as plain data, as the evidence module has it. It needs no import.
- The module test also expects no `import failed` line on the log stream, as a check that the grouped form is not printed there.
- The line has the form `render failed: <message>`, as the skew and older-core cases and the trial have it.
- The pinned library `v1.0.0-beta.14` holds the typed error, so no dependency moved.
- The docs writer took the new item in `references/render-path.md` as the one doc that the plan named, and found no other doc that names the old text.

## Decisions of the build session

- The test command. `task test` runs `task test:integration`, which needs the cluster `kind-opm-dev`, and the plan uses no cluster. The build ran `task test:unit` and `env -u OPM_CONFIG go test ./tests/e2e/... -count=1 -timeout 25m`, with `KUBECONFIG` unset and `HOME` on an empty folder, as the earlier builds of this road did. No integration program ran.
- The writers ran on the model that the parent session named.

## Failures, disputes and stops

- Bugs fixed, bugs left, fix slices, leads: none.
- Disputed tests: none. Guard tests: none.
- Base failures and checkout failures: none.
- Failed checks: none.
- Stop: the build ends after this report. Verify does not start in this session, because a question of the owner is still open: whether a second slice joins this change.

## Project rules and checks

- Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules
- Check command: `task check:commit`, exit 0 at the code commit; not run at the tests commit.
- Owner's standing answers for the builds of the V1 road: none was applied in this build.

## Resumed run: slice S2

Base: main

This run is a resume, and it counts as a stop of the build. It resumed at slice S2, step (a). Slice S1 and its commits come from git, as the first part of this report gives them. This part does not hold the assumptions, bugs and failed checks of the first run.

### Before the slice

- The start checks: no old place; `check_config.py` exit 0; the fresh-base check printed `FRESH` (`main` and `origin/main` at `634a65a6`).
- The build check: `gates.json` holds the plan gate (`reviewed`, result `approve-with-changes`, recorded in `e64ceef6`). This run recorded no gate, pushed nothing and edited no pull request.
- The trailer read: S1 has its tests commit `590f2ec9`; the newest `Refine-Of` commit is `8c67ba0b`; no tests commit stands below it for an open slice, so S2 started at (a). Claims and the base checks were not run again, because the run is a resume.
- The operation guidance of the apply instructions does not clash with the steps of the build.

### Slice S2: a release with several core majors resolves the same in every run

- Gate: S2 depends on none.
- Test writer. `internal/modref/core_test.go` (new): `TestCoreMajors_SameResultInEveryOrder`, `TestCoreMajors_VersionOrderNotTextOrder`, `TestCoreMajors_NoCorePath`. `internal/modref/resolve_test.go`: `TestResolve_ReleaseWithSeveralCoreMajors`, with the subtests "a release that lists core v1 and v2 is selected by a CLI on either" and "the skip reason names every core major that the release lists". `internal/modref/registry_test.go`: the helper `testRegistryCores` and the type `testModuleCores`; `testRegistry` keeps its rows and its signature and calls the new helper. `internal/cmd/instance/init_core_test.go` (new): `TestCorePinOf_ReleaseListsTheCLIMajorAndAnother`, `TestCorePinOf_NeitherMajorIsTheCLIs`, `TestCorePinOf_OneCoreMajorKeepsItsCore`, `TestCorePinOf_NoCoreIsRefused`. Stubs: `CoreMajors` in a new `internal/modref/core.go` and `corePinOf` in `internal/cmd/instance/init.go`, each a panic "not implemented"; one wiring line, the import of `cuelang.org/go/mod/modfile` in `init.go`. No guard test.
- Red check (session, each test alone): the three `CoreMajors` tests and the four `corePinOf` tests failed on the stub's "not implemented" panic. The selection subtest failed with `Received unexpected error` (the walk refused a release that it must select). The skip-reason subtest failed with `expected: ...Reason:"requires core v2 or v3"`, `actual: ...Reason:"requires core v2"`.
- Disputed test. The first code writer disputed `TestCorePinOf_NoCoreIsRefused`: it expected the headline to hold `example.com/modules/web_app@v1 v1.0.6`, while task 2.6 keeps the refusal of today word for word, which prints `example.com/modules/web_app@v1.0.6 declares no opmodel.dev/core dependency`. The session set the code aside (the test lock held; the three code files went to a stash) and started a fresh test writer for a ruling. Ruling by the spec: the spec backs the code writer (the scenario and task 2.3 fix no form of the version; task 2.6 fixes the refusal of today word for word). The test writer replaced the two `Contains` lines with `Equal` on the headline and on the action of today. Red check of the corrected test: it failed on the stub's panic. Correction commit: `e9467668`. The session then brought the set-aside code back from its own stash entry.
- Code writers. The first wrote `CoreMajors` (the core paths only, sorted with `semver.Compare`, duplicates removed), `coreMajorsOf` and the walk in `resolve.go` (`slices.Contains` on the listed majors, `requires core ` and the majors joined by ` or `), and `corePinOf` (the major of the cli when it is listed, else the highest; the version by its key; the refusal of today), with `corePin` calling it. A fresh code writer after the ruling read that code against tasks 2.4 to 2.6, kept it unchanged, and ran the gates of task 2.7: `task fmt:check`, `task vet`, `task lint` (0 issues), `task cite-lint`, `task openspec:check` (70 passed), `task test:unit` and `task docs:bundle:check`, each exit 0. Both `grep -n "range mf.Deps"` lines of tasks 2.5 and 2.6 print no line.
- Test lock against `e9467668`: no test file differs.
- At the code commit (session): `task test:unit` exit 0 (34 packages ok); the e2e suite exit 0 (48 passed, 6 skipped); `openspec instructions apply` gives 13 of 13 tasks done; `task check:commit` exit 0 (`0 issues.`, `Totals: 70 passed, 0 failed`).

### The docs pass

The docs writer corrected one entry of `GLOSSARY.md`, "Core-compatible walk": the walk takes the highest major whose dependency list holds the core major of the cli, and a release that lists several core majors counts as built on each of them. It found the README line "highest major built on this CLI's core", the help of the commands and `docs/site/` still true. Its own run: `task docs:bundle:check` exit 0, `task cite-lint` exit 0. Docs commit: `0a1e51e8`. After it: `task check:commit` exit 0 before the commit and again after it; `task test:unit` exit 0; the e2e suite exit 0 (48 passed, 6 skipped) on a new empty `HOME`.

### Assumptions of the writers

- How does the helper write a module file with several core majors? A new type `testModuleCores` and the helper `testRegistryCores`, so the positional rows of `testModule` stay as they are; each core major `vN` is written at `vN.0.0`.
- How does the walk test pass the core major of the cli? It calls `Resolve` with `Request{CoreMajor: ...}`, because the existing helper of the file fixes core at `v1`.
- How are the module files of the init tests made? With `modfile.Parse`, module `example.com/modules/web_app@v1`, language `v0.17.0`; the refused version is `v1.0.6`.
- Which path only starts like the core path? `opmodel.dev/core-extra@v1`, beside the catalog path `opmodel.dev/catalogs/opm@v4`.
- Is "no file is written" of the refused init tested? Not by these tests: `corePinOf` returns before any write, and the write belongs to the existing init path.
- Is "the same in every run" of the init pin tested? By the fixed input of `corePinOf`; the tests do not shuffle the map of the module file.
- What does the dispute ruling assert of the action? The action of today word for word, with `Equal`, because task 2.6 fixes it.
- Can `CoreMajors` see one core major twice? Not from a map of keys; it removes duplicates anyway.
- Which version order sorts the majors? `semver.Compare`, the order that `majorsDescending` of the same package uses.
- Is a dependency key with no `@` read? No, as before.
- Does the README line on the walk need a change? No: a release counts as built on each core major that it lists.

### Decisions of the build session

- The test command. As in the first run: `task test:unit` and `env -u OPM_CONFIG go test ./tests/e2e/... -count=1 -timeout 25m` with `KUBECONFIG` unset and `HOME` on an empty folder, in place of `task test`, which needs the cluster `kind-opm-dev`.
- The writers ran on `sonnet`, as the parent session named; one sub-agent at a time.
- The scopes: `modref` for the first tests commit and the code commit (the core read lives in `internal/modref`), `instance` for the correction (its test is in `internal/cmd/instance`), `glossary` for the docs commit. The plan names no scope.
- The selection subtest can pass on the code before the change in some runs, because the old read follows the order of a map (by an estimate that was not measured, about one run in four for the two calls of the subtest). It was red in the red check, and the skip-reason subtest and the `CoreMajors` tests are red in every run on that code.
- After the docs commit, the first e2e run reused a `HOME` folder that held a CUE cache from the earlier run (the folder could not be removed: read-only cache files). It passed; the session ran it again on a new empty folder, which passed too.
- Rule breaches of the writers, with no effect on the result: the first test writer wrote its files with shell heredocs, and the first code writer inserted two import lines with `sed -i`, where the brief asked for the Edit and Write tools. The session read each diff before its commit.

### Failures, disputes and stops

- Disputed tests: one, `TestCorePinOf_NoCoreIsRefused`, ruled by the spec for the code writer; correction commit `e9467668`.
- Bugs fixed, bugs left, fix slices, leads: none.
- Guard tests: none.
- Base failures and checkout failures: none.
- Failed checks: none of the red check, the test lock, the test command or the check command. The first code writer's `task test:unit` exited non-zero on the disputed test only, before the ruling.
- Stop: this run is a resume (see above).

### Project rules and checks of this run

- Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules
- Check command: `task check:commit`, exit 0 at the code commit and at the docs commit; not run at the two tests commits.
- Owner's standing answers for the builds of the V1 road: none was applied in this build.
