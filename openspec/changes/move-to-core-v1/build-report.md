# Build report: move-to-core-v1

Base: main

The local branch `main` of the build's checkout was 7 commits behind `origin/main` (`659500a4`), so every range of the build used `origin/main`.

This report covers slice S1 only. The parent session asked the build to stop after S1: slice S2 needs the controller's install module on core 1, which is not published yet, and slice S3 needs a commit of the org workflow repo that does not exist yet. The run that builds S2 resumes at S2, step (a), and writes this file again for the whole build. No docs pass has run yet: it runs after the last slice.

## Slices and commits

| Slice | Commit | Title | Role |
| --- | --- | --- | --- |
| S1 | `42dfc87b` | `test(kernel): move the tests and the cascade suite to core 1` | tests commit |
| S1 | `3fca54b7` | `test(fixtures): move the fixtures to core 1.2.0 and catalog 4.9.0` | tests commit (the fixtures) |
| S1 | `09e1e3f7` | `test(kernel): name core 1 in test skip messages and comments` | tests commit (text of test files) |
| S1 | `65de0493` | `feat!: build the cli on core 1.2.0` | code commit |
| S2 | none | | not started |
| S3 | none | | not started |

## Decisions of the build session

- **The fixtures have a tests commit of their own.** The test-file patterns of the repo include `tests/**` and `**/testdata/**`. Tasks 1.10 to 1.13 change files under them, and they need the code of the slice first (the cascade scripts, the library move, the seeded fixture). So the code step of S1 ran in two parts with fresh writers, as the controller and library builds of the same road did. After the first part and task 1.13, the session checked every changed line under the test paths by a script: the import lines of the core path, the core keys and their versions, the catalog pins, the podinfo version in `identity/` and in its consumer, and five comment lines that name the core line. It committed those 21 files with the trailer of the slice. The second part worked under the test lock against the newest tests commit.
- **A third tests commit for the text of test files.** Task 1.17 names the comments and skip messages of the tests. Nine Go test files outside tasks 1.1 to 1.7 still said `core v2 schema unavailable` or named the core 2 line. A fresh writer changed only those comment and skip lines, and the session committed them with the trailer of the slice, before the second code part.
- **The first tests commit holds the test part of the cascade patch.** The test writer applied the patch with `git apply --include` for `.tasks/cascade/test.sh` and the two `testdata` files; the code writer applied the rest. The three sha256 values of the design hold.
- **The session ran tasks 1.13 and 1.14 itself.** The briefs of the writers forbid every publish. The session started its own registry, seeded it, ran `FIX=1 hack/fixtures.sh consumers`, then `task test:fixtures` and the three publish dry runs. It wrote no file by hand.
- **The local registry.** A registry that this build did not start ran at `localhost:5000`. The build did not use it. It started its own registry, `registry:2`, as container `30d09f16f842` (`cli-move-build-registry`) on `127.0.0.1:5077`, and stopped and removed it after the code commit. The mixed mapping of the build was `testing.opmodel.dev=localhost:5077+insecure,opmodel.dev=ghcr.io/open-platform-model,registry.cue.works`. The seed published the tree's fixtures under `testing.opmodel.dev` only. Nothing was published under `opmodel.dev`.
- **The test command.** `task test` runs the integration programs, which need a cluster, and section 1 runs no cluster test. The build ran the form of task 1.15: `task test:unit` and `env -u OPM_CONFIG go test ./tests/e2e/... -timeout 25m`, with `KUBECONFIG` unset, `HOME` on an empty folder, and the mapping in `CUE_REGISTRY` and `OPM_REGISTRY`. The owner's earlier answer that leaves out the integration program `tests/integration/apply-staging` (open-platform-model/cli#402) is not needed here, because no integration program ran.
- **The red check of S1.** With the kernel still on core 2, the tests that read core 1 failed on the core major: `mismatched major version suffix in "opmodel.dev/core@v2" (version v1.0.0-alpha.6)` in `internal/platform` (one subtest panics on it, and the rest of that package was run apart, red the same way), the older-core refusal naming release `2.0.0-alpha.12` and not `1.2.0`, the report `highest major on core v2`, and the fixtures still on core 2 (`the podinfo fixture must pin core`). The session took these as the right reason, as the controller and library builds did. The offline cascade suite failed with `catalog v4.8.0 pins no opmodel.dev/core@v2`.
- **Guard tests.** The made core literals of `internal/config`, `internal/modref`, `internal/workflow/render/advisories_test.go`, `internal/config/platform_hint_forms_test.go`, the golden of `internal/instinit`, the vet tests of `internal/cmd/module` and the two tidy tests of the e2e suite passed before the code. They guard behaviour that stays, on made values. No break check ran for them: each is an existing test whose assertions did not change, only its made values. The two skew tests of the e2e suite skip before and after the code.
- **No tracked module file pins core 2.** Two tracked module files under `openspec/changes/archive/` still name `opmodel.dev/core@v2`. They are archived evidence, which the design keeps as history, so the search of the scenario left out the archive.

## Assumptions of the writers

- Test writer. The older-core platform tests use core `v1.1.0` (question: which older core). The unit test asserts the release literal `1.2.0`, because `schema.ProvidedBySince` of the old library names another release (question: literal or library value). The skew tests skip when the examples' catalog pin is not newer than `v4.9.0`, with the message `no catalog build older than v4.9.0 exists on core 1 to skew against (the examples pin <pin>)` (question: the wording of the skip). The modref data holds v1 on core v1 and v2 on core v2, and the "nothing compatible" case holds core v2 and v3 (question: which made registry). Two assertions were added to `TestE2E_InstanceInit_PublishedFixture` (core 1 is written, core 2 is not) and one `require.NotNil` to `TestFromInstanceFile_UnsetRequiredValuesAreNamed`, so that the test is red on an assertion (question: how to make the scenario red before the code). `internal/modref/registry_test.go`, which is not on the May affect list, changed its made core major.
- Code writer, part 1. The comments `(core@v2 line)` in two `tests/integration` test modules follow the import text (question: does the comment follow). `tests/integration/inst-tree/testdata` is not on the crossing list and has no dependencies, so only its comment changed (question: does task 1.11 include it). `examples/README.md` keeps "the core v2 crossing" as history (question: is it still true).
- Comment writer. The comment `// Core v2:` in `internal/workflow/render/moduleref_test.go` became `// Core:`, because it describes how the schema carries the module path (question: which major the comment names).
- Code writer, part 2. Three error messages of `opm module vet`, `opm module publish` and `opm catalog publish` said that the command "requires a core v2 schema". They now say "requires a core schema that defines it" (question: how to word a requirement that is now false). `references/render-path.md` named the core 2 line and was corrected (question: is it a doc of the change). The `main` side of the record resolved from its own pins, with no module command run in it (question: which tree is "before").

## Bugs, fix slices and leads

None.

## Disputed tests

None.

## How the pins moved

- Task 1.8: the patch applied in two parts, as above. `cascade.sh` `c86465a7094a2623b4b320f09998dae3de1296ed4876d9074aa047095f9505af`, `pins.sh` `ff8aa759875a05499c6fab2a583918cd962ab8efefa356d44cacce165593d99f`; `classes` keeps `4a0a74ffea8d3415b2edcb634ab143a7d84011bc7da0eecf39f3d66536d0e528`. `test.sh`, `testdata/older.tsv` and `testdata/s1-calls.txt` equal the planned files.
- Task 1.9: library `v1.0.0-beta.10` to `v1.0.0-beta.11`; `go mod tidy` moved no other module. No `replace` line. `DefaultCorePath` is `opmodel.dev/core@v1`.
- Task 1.11: `cue mod get` and `cue mod tidy` in the 14 module directories. `.cascade-hold` is removed, and `.cascade-frozen` equals the planned file.
- Task 1.12: `CASCADE_ALLOW_DIRTY=1 task -x deps:cascade`, resolver of the org workflow repo at `ab6d03ca` (its `origin/main`, by `git archive`): exit 0, no warning. It moved `hack/kind-platform.yaml` 4.8.0 to 4.9.0, the three templates 1.0.6 to 1.0.7 and podinfo 0.1.15 to 0.1.16. A second run exited 3. `.tasks/cascade/pins.sh WORKTREE` prints `opmodel.dev/core@v1 core shipped v1.2.0`.
- Task 1.13: `hack/fixtures.sh seed` exit 0 into the build's own registry; `FIX=1 hack/fixtures.sh consumers examples tests/e2e/testdata/controller-owned` exit 0 (each consumer lost its core 2 block); the same check without `FIX` exit 0. No tracked module file outside the archive names `opmodel.dev/core@v2`.
- Task 1.14: `task test:fixtures` with the mixed mapping exit 0 (publish gates, seed, consumers, `PASS: render-parity`). `opm module publish templates/<name> --dry-run` with the cli of the tree: GO at `v1.0.7` for each of the three templates. GHCR still holds `v1.0.6` as the newest of each template and `v0.1.15` as the newest podinfo.
- No pin was edited by hand.

## The record

Section 12 of `evidence/01-cli-on-core-v1/README.md`: `origin/main` `659500a4` (library `v1.0.0-beta.10`, core `v2.0.0-beta.4`, catalog `v4.8.0`) and the built branch (library `v1.0.0-beta.11`, core `v1.2.0`, catalog `v4.9.0`). The module-apply test module renders to equal bytes. The three templates and the podinfo fixture differ only in the lines that hold the module's own version, and their hashes equal those of the trial.

## Checks

Each check ran alone, and the session read its exit code.

- Before the first slice: `task check:commit` exit 0 (`Totals: 70 passed, 0 failed`); `task test:unit` exit 0 (34 packages ok); the e2e suite on the GHCR mapping exit 0 (50 passed, 4 skipped for no cluster). A first e2e run with a mapping that did not route `testing.opmodel.dev` failed in four tests on `podinfo has no published versions`; that was the session's mapping, not a failure of the base.
- Red check: as above. At least one test of each changed package that reads the core major was red.
- Test lock after the code step: no test file differs from `09e1e3f7`.
- At the code commit (session): `task test:unit` against the build's registry exit 0, 34 packages ok; the e2e suite exit 0, 48 passed, 6 skipped; `task check:commit` exit 0 (`0 issues.`, `Totals: 70 passed, 0 failed`); `CASCADE_TEST_SET=offline task -x deps:cascade:test` on the committed tree exit 0 (14 PASS, S16 and the network scenarios skipped).
- Task 1.18 (code writer, part 2): `task fmt:check`, `task vet`, `task lint` (`0 issues.`), `task openspec:check` (70 passed), `task test:unit`, the e2e suite, the offline cascade suite, `task cascade:wiring:check` and `task docs:bundle:check` (`cli OK (21 pages)`), each exit 0.
- Skips of the e2e suite: `TestE2E_InstanceBuild_SkewWarnsByDefault` and `TestE2E_InstanceBuild_SkewRefusedByConfig` skip for this change (`no catalog build older than v4.9.0 exists on core 1 to skew against (the examples pin v4.9.0)`). `TestE2E_Controller_InstallUninstallLifecycle`, `TestE2E_InstanceBuild_ReadsTheNamedContextsClusterPlatform`, `TestE2E_ThinEditor_ValuesRoundTrip` and `TestE2E_Delete_ControllerOwnedDelegates` skip because no cluster is reachable, as on `main`.
- Red until slice S2, as the owner accepted: `task deps:release-check` exits 1 with `release-pin: rendering opmodel.dev/modules/opm_controller 0.1.2: Kernel.SynthesizeInstance: instance synthesis: ... import failed: .../opm-synth-instance/instance.cue:4:2: cannot find package "opmodel.dev/core@v1"`. The required check `E2E (kind, embedded operator)` installs the same pinned module and cannot pass before S2; the build did not run it. Scenario S17 of the full cascade set renders the same module; the full set did not run. Nothing else is red.
- Failed checks: none of the red check, the test lock, the test command or the check command failed.
- Tools: `GOTOOLCHAIN=go1.26.10`; golangci-lint 2.11.4 (the version of `.golangci-lint-version`) first on `PATH`; `cue` v0.17.1; Task 3.52.0. Shellcheck and zizmor were not needed.

Project rules: i2c.yaml repo.rules.commit, i2c.yaml repo.rules.release, AGENTS.md ## Text rules

Check command: `task check:commit`, exit 0 at the code commit

The docs pass has not run: it runs after the last slice.

### Answers

None.
