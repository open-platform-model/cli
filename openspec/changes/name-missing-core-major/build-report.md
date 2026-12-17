# Build report: name-missing-core-major

Base: main

The fresh-base check printed `FRESH`: the branch starts at `origin/main` (`634a65a6`).

## Slices and commits

| Slice | Commit | Title | Role |
| --- | --- | --- | --- |
| S1 | `590f2ec9` | `test(cmd): cover the print of a module with no core at major 1` | tests commit |
| S1 | `7ffb1917` | `fix(cmd): name the missing core major of a module in its render error` | code commit |

No doc changed, so the build makes no docs commit.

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
