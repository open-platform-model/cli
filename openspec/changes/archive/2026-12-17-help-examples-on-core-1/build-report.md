# Build report: help-examples-on-core-1

Base: main

The lines of the default-branch rule printed `main`. The local `main` is older than the remote (it stands at the release of 1.0.0-beta.17), so every comparison of the build used `origin/main`. The fresh-base check printed `BEHIND: 1 commits of origin/main are missing` on the working branch: the install page change (open-platform-model/cli#431). The method asks for no merge on a working branch, so the branch was not brought up to date. None of the files of #431 is in this change.

Autonomy: `run`, from `global.autonomy` of the workspace `i2c.yaml`. The plan gate was recorded before the build (`gates.json`: reviewed, approve).

## Slices

### S1: The version examples name a release on core 1

- Tests commit: `2dcfc9f1` test(cmd): cover the pinned release examples on core 1 (trailer `Tests-For: S1`, checked with `git log -1 --format='%(trailers)'`).
- Code commit: `66ae5889` fix(cmd): name a release on core 1 in the version examples.
- Red check: passed at the first round. All four new tests failed on an assertion on the old `1.0.4` text, none on a build error: `TestParseSelector` (`internal/modref`), `TestNewModuleBuildCmd_HelpPinsAReleaseOnCore1` and `TestNewModuleApplyCmd_HelpPinsAReleaseOnCore1` (`internal/cmd/module`), `TestNewInstanceInitCmd_HelpPinsAReleaseOnCore1` (`internal/cmd/instance`).
- Test lock: clean (no test file differs from the tests commit).
- Task 1.7: `task docs:bundle` exit 0 (21 pages); the built page of `opm module` holds `opm module build opmodel.dev/modules/web_app --version 1.1.0 -f values.cue`, and the built bundle holds no `1.0.4`. `task docs:bundle:check` exit 0.
- Task 1.8: `task lint` exit 0 (0 issues); `task check:commit` exit 0; the test suites as below.

## Assumptions of the writers

- Test writer: "the help" of a command is the whole text that `--help` prints (the long text, the usage and the flag lines), so the check for no `1.0.4` covers the flag help too.
- Test writer: each string that the spec names stands on one line of the help today, so the change of the number in place keeps the line wrap.
- Test writer: the refused value `v1.0.4` stays in the table beside the new `v1.1.0`, to keep the old coverage.
- Test writer: the other `1.0.4` rows of `modref_test.go` (a valid pin, the echo of the user's input in a path refusal, the report rows) are no help text and stay.
- Test writer: the exit code 2 and "no registry access" of the scenario "Malformed selector" are covered as the existing table test covers them: `ParseSelector` is a pure parser, and the test requires the refusal error type.
- Code writer: none.
- Docs writer: no doc needed a change (see The docs pass).

## Bugs, fix slices, leads

- Bugs fixed: none. Bugs left: none. Fix slices: none.
- Lead: nothing keeps the number `1.1.0` true when the cli moves to another core major; no test reads the registry (named in the decisions as the least confident choice).

## Disputed tests and guard tests

- Disputed tests: none.
- Guard tests: none.

## Test command, base failures and changed forms

The test command `task test` runs the unit, integration and e2e suites. The integration suite needs a Kubernetes cluster, and no cluster may be used or created on this machine. So the build ran the parts that need no cluster, each alone, with a fresh home folder (no kubeconfig) and the registry mapping `opmodel.dev=ghcr.io/open-platform-model,registry.cue.works`:

- `task test:unit`: exit non-zero, with two failures only (below). 28 packages ok.
- `go test ./pkg/... ./hack/...` (the unit task stops before them): exit 0.
- `go test ./tests/e2e/... -count=1 -timeout 25m -v`, with `OPM_CONFIG` unset: 49 passed, 6 skipped (no cluster), 4 failed (below).
- `task test:integration`: not run, because it needs a cluster.

Six tests fail before and after the change, in the same way. Each needs the fixture registry `testing.opmodel.dev`, which this machine does not serve to the build:

- `TestInstanceBuild_UnreachableClusterFallsBackToDeps` (`internal/cmd/instance`): `testing.opmodel.dev/modules/cli/podinfo@v0.1.16: module not found`.
- `TestResolveInstanceArg_RegistryBackedInstancePackage` (`internal/cmdutil`): the same error.
- `TestE2E_InstanceInit_PublishedFixture`, `TestE2E_ModBuild_PublishedModuleWithMajor`, `TestE2E_ModBuild_PublishedModuleWithoutVersion`, `TestE2E_ModBuild_PublishedModulePinnedWithValues` (`tests/e2e`): `testing.opmodel.dev/modules/cli/podinfo has no published versions`.

They failed the same way on the plan head, before any line of the change existed, and the change touches no file of these tests or of the code they reach. The session did not put them to the owner, and writes no record line for them: they are named here as not runnable on this machine.

## Failed checks

- None. The red check, the test lock and the check command passed at the first try.

## Stops

- None.

## Commit and check lines

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules

Check command: `task check:commit`, exit 0, "Totals: 70 passed, 0 failed (70 items)"

## The docs pass

No doc changed, so the build made no docs commit. The docs writer found `--version 1.0.4` twice in `README.md` on this branch. Both lines come from the older base: on `origin/main` the install page change already replaced them with `X.Y.Z` and `<version>`, and this change does not touch `README.md`. The command reference of the docs site is built from the help.

## Fix round

Base: main (every comparison used `origin/main` at `601edb40`, because the local `main` is older than the remote).

The first verify pass had one finding, F1: six tests fail on this machine because they need the fixture registry `testing.opmodel.dev`, and no `base` record answered them. Each fails the same way, alone, on a clean worktree of `origin/main`, and the change touches no file of these tests.

- F1, route Owner (a base failure). The owner answered on 2026-12-17: "Keep them out, here and for the same failure in the later V1 changes". The failure is tracked in open-platform-model/cli#433. Outcome: kept out, one record line per test below. The pull request checks on GitHub, where CI serves the fixture registry, still pass.
- No finding went to Fix or Test first, so this round started no writer and made no tests commit and no code commit.
- Leads of the first pass, for the owner: the number `1.1.0` in four strings and four tests goes stale again at the next core major (Shotgun Surgery, judgement call); the help test of `instance init` captures the help inline while the module tests use a helper (Duplicated Code, judgement call); the scope `cmd` of the tests commit and the code commit also covers `internal/modref` (judgement call); the two failing unit tests pass with a warm CUE cache, so their result depends on the order of the tests (also on the base).

### Answers

- Answer: base | 601edb404d09d81b5a031935cc348d417c3f100e | keep | TestInstanceBuild_UnreachableClusterFallsBackToDeps (internal/cmd/instance), testing.opmodel.dev/modules/cli/podinfo@v0.1.16 module not found, tracked in open-platform-model/cli#433 | 2026-12-17T18:14Z
- Answer: base | 601edb404d09d81b5a031935cc348d417c3f100e | keep | TestResolveInstanceArg_RegistryBackedInstancePackage (internal/cmdutil), testing.opmodel.dev/modules/cli/podinfo@v0.1.16 module not found, tracked in open-platform-model/cli#433 | 2026-12-17T18:14Z
- Answer: base | 601edb404d09d81b5a031935cc348d417c3f100e | keep | TestE2E_InstanceInit_PublishedFixture (tests/e2e), testing.opmodel.dev/modules/cli/podinfo has no published versions, tracked in open-platform-model/cli#433 | 2026-12-17T18:14Z
- Answer: base | 601edb404d09d81b5a031935cc348d417c3f100e | keep | TestE2E_ModBuild_PublishedModuleWithMajor (tests/e2e), testing.opmodel.dev/modules/cli/podinfo has no published versions, tracked in open-platform-model/cli#433 | 2026-12-17T18:14Z
- Answer: base | 601edb404d09d81b5a031935cc348d417c3f100e | keep | TestE2E_ModBuild_PublishedModuleWithoutVersion (tests/e2e), testing.opmodel.dev/modules/cli/podinfo has no published versions, tracked in open-platform-model/cli#433 | 2026-12-17T18:14Z
- Answer: base | 601edb404d09d81b5a031935cc348d417c3f100e | keep | TestE2E_ModBuild_PublishedModulePinnedWithValues (tests/e2e), testing.opmodel.dev/modules/cli/podinfo has no published versions, tracked in open-platform-model/cli#433 | 2026-12-17T18:14Z

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules

Check command: `task check:commit`, exit 0, "Totals: 70 passed, 0 failed (70 items)", before the commit of this section
