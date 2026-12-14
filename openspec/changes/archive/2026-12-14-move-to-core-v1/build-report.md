# Build report: move-to-core-v1

Base: main

The local branch `main` of the build's checkout was 7 commits behind `origin/main` (`659500a4`), so every range of the build used `origin/main`.

This report covers the whole build. It ran in two runs. The first run built S1 and stopped, because S2 waited for the controller's install module on core 1 and S3 for a commit of the org workflow repo; it committed a report of S1 (`b3d26c15`). This run resumed at S2, step (a), after the parent session named both: the install module `opmodel.dev/modules/opm_controller` `0.2.0`, which deploys the controller `v1.0.0-beta.11`, and the org workflow commit `7069e467ddbfcfa6a4702018f6d130a00dfea0bb` (open-platform-model/.github#44). The branch was not behind `origin/main` at the resume, so no merge ran. This file replaces the report of S1.

## Slices and commits

| Slice | Commit | Title | Role |
| --- | --- | --- | --- |
| S1 | `42dfc87b` | `test(kernel): move the tests and the cascade suite to core 1` | tests commit |
| S1 | `3fca54b7` | `test(fixtures): move the fixtures to core 1.2.0 and catalog 4.9.0` | tests commit (the fixtures) |
| S1 | `09e1e3f7` | `test(kernel): name core 1 in test skip messages and comments` | tests commit (text of test files) |
| S1 | `65de0493` | `feat!: build the cli on core 1.2.0` | code commit |
| S1 | `b3d26c15` | `docs(openspec): report the build of the first slice of move-to-core-v1` | report of the first run |
| S2 | `caaa7e64` | `test(controller): cover the default install apart from pin 0.2.0` | tests commit |
| S2 | `006b513f` | `test(controller): cover the newer-version refusal above any pin` | tests commit (dispute correction) |
| S2 | `c2d1cfa7` | `fix(deps): pin the controller install module 0.2.0 on core 1` | code commit |
| S3 | `9e5bf004` | `test(cascade): check the recorded cascade files at the pinned commit` | tests commit |
| S3 | `492d3643` | `ci(deps): pin the cascade to .github 7069e46` | code commit |
| docs | `fe85f40b` | `docs: name core 1 in the examples and the cascade key` | docs commit |

## Slice S2: the controller pin

- Test writer: no test named the old pin as a literal. Two unit tests fed a fake registry an "other" module version `0.2.0` beside the pin; with the pin at `0.2.0` the fake would overwrite the pinned entry. The writer moved that other version to `0.1.5` in `internal/controller/plan_install_test.go` and `internal/cmd/controller/controller_test.go`. Both are guards: they pass before and after the pin move.
- Red check: the seam's check, `task deps:release-check`, was red for the right reason: `release-pin: rendering opmodel.dev/modules/opm_controller 0.1.2: ... cannot find package "opmodel.dev/core@v1"`.
- Code writer: `task controller:pin VERSION=0.2.0`, exit 0, `pinned opmodel.dev/modules/opm_controller 0.2.0 (deploys opm-controller v1.0.0-beta.11; 4 CRDs in internal/controller/crds)`. Only `internal/controller/pin.go` and the four manifests under `internal/controller/crds/` changed. `task deps:release-check` exit 0.
- Disputed test: `TestPlanCRDsOnly_RefusesCRDsOfANewerModuleVersion` in `internal/controller/install_test.go`, a test from `main`. It labelled the installed CRDs with module version `0.2.0` as "newer than the pin"; with the pin at `0.2.0` that is no longer newer, and the test failed at `require.ErrorAs(..., &targetErr)`. The session set the code aside (`git stash` of the pin files only). Ruling of a fresh test writer: the spec backs the code writer (`openspec/specs/controller-lifecycle/spec.md`, requirement "CRDs-only install does not replace the CRDs of a newer module version": a `module.opmodel.dev/version` label "newer than the pinned module version"). Correction in `006b513f`: the label and the three message assertions use `9.0.0`, a version above any pin. It passes on the old pin and on the new one (a guard). The session brought the set-aside work back and ran the gates of task 2.4 itself, with no second code writer, because the code was the pin task's output and did not change.
- After the pin move, the checks that were red by design after S1 are green: `task deps:release-check` exit 0 (`docs-pins: ok, a docs bundle exists for core 1.2.0, library 1.0.0-beta.11, opm-controller 1.0.0-beta.11`; `release-pin: ok (no replace, published OPM pins, no dev template pins, controller module pin served and consistent, docs bundles exist for every docs pin)`), and S17 of the full cascade set (`PASS S17 module pin moves`).

## Slice S3: the pin of the org workflows

- Before S3 the session compared the record of the org workflow commit with the tree: `mirror_sources` of `.github/scripts/cascade/wiring/lib.sh` at `7069e467` records `pins.sh` `ff8aa759…d99f`, `classes` `4a0a74ff…e528` and `cascade.sh` `c86465a7…05af`, equal to the tree; its `wiring-check.sh` has the same bytes as `.tasks/cascade/wiring-check.sh`; the commit is the head of that repo's `main`.
- Test writer: the case "W1 the pinned commit records the tree's cascade files" in the full set of `.tasks/cascade/test.sh`. It reads the one pinned commit from the workflows, fetches `wiring/lib.sh` at that commit with `curl` (no token), and compares the recorded sha256 of each cascade file with the tree. Red before the code: `FAIL W1 ...: at 70abeb08: .tasks/cascade/pins.sh (recorded 3f2479dbebd8, tree ff8aa759875a), .tasks/cascade/cascade.sh (recorded c7f4667ddefe, tree c86465a7094a)`.
- Code writer: the six references in five workflow files name `7069e467ddbfcfa6a4702018f6d130a00dfea0bb # .github main`; `references/cascade-wiring.md` says that a pull request that changes a recorded cascade file moves the pinned commit in the same pull request.
- The scenario "A .github change arrives as one pin pull request" is covered by `task cascade:wiring:check` (the references agree) and by W1 (exactly one pinned commit); the title of that pull request cannot be checked from the tree.

## The full cascade set

`task -x deps:cascade:test`, at `492d3643`, with `CUE_REGISTRY` on the mixed mapping of the build's registry and `CASCADE_RESOLVER_REAL` on the resolver of the org workflow commit `7069e467`.

- With a cold CUE cache (a new `HOME`): exit 1, 17 PASS and 3 FAIL. S2 older pins, S4 frozen and S9 second move fail with `cannot determine module graph: testing.opmodel.dev/modules/cli/podinfo@v0.1.16: module ... not found`. Every other case passes, among them S16 module-only move, S17 module pin moves and W1 the pinned commit records the tree's cascade files.
- The cause: `.tasks/cascade/cascade.sh` sets `CUE_REGISTRY` to a fixed GHCR mapping for `testing.opmodel.dev` and `opmodel.dev`, so the task does not read the seeded registry, and GHCR holds podinfo `v0.1.16` only after the merge publishes it. This is the state that `proposal.md` expects for the check `Cascade task (network)` until the merge.
- The first run of the build exited 0 with 22 PASS. It ran in a `HOME` whose CUE cache already held podinfo `v0.1.16` from the unit and e2e runs against the seeded registry, so that pass came from the cache and does not show that the three cases pass against the seeded registry. Verify found this (finding F3 of the first pass).
- So the last gate of task 3.4, "the full set passes against the seeded registry", does not hold as worded before the merge. The finding is with the owner (section Fix round).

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

- S2 test writer. A fake version equal to the new pin counts as a pin literal, because it breaks once the pin moves (question: what task 2.1's "old pin as a literal" covers); `0.1.5` lies below the pin and above `0.1.0`, so `0.3.0` stays the floating-newest fake (question: which value).
- S2 code writer. The e2e suite "passes as in task 1.15" with the cluster tests skipped (question: what passes means with no cluster). The hits of `v1.0.0-beta.10` in `GLOSSARY.md`, `docs/site/diagnostics/*` and `internal/workflow/apply/apply.go` name a past cli release, not the pin, and stay (question: which hits the pin move made false).
- S2 dispute writer. A literal `9.0.0` stands for "newer than the pin", as `TestInstall_CRDsOnlyIgnoresAnotherModulesVersion` already does, and is not derived from `PinnedModuleVersion` (question: which value stands for newer).
- S3 test writer. The case is named W1, after the S and M ids of the suite (question: its id). It runs at the end of the network block, in the full set only (question: where). The pinned commit is read from both the `uses: ...@<sha>` and the `ref: <sha>` forms, and the case fails when the workflows name more than one commit (question: how a half-moved pin shows).
- S3 code writer. The mention of `70abeb08` in `evidence/01-cli-on-core-v1/README.md` records what the trial ran and stays (question: is it false now). The new paragraph of `references/cascade-wiring.md` goes into its section "The SHA pin" (question: where).
- Docs writer. `examples/README.md` named "the OPM v2 line" as the schema line of the examples and now names core 1; `references/release-cascade.md` names the core key and the stop on a module file without it. `.cascade-hold` stays in the docs as a mechanism of the cascade, because only this repo's entry was removed (question: does the mention stay).

## Bugs, fix slices and leads

None.

## Disputed tests

- `TestPlanCRDsOnly_RefusesCRDsOfANewerModuleVersion` (`internal/controller/install_test.go`), a test from `main` that the pin move broke. Ruled by the spec, for the code writer; corrected in `006b513f`. The section on S2 above gives the evidence.

## Guard tests

- S1: the made core literals of `internal/config`, `internal/modref`, `internal/workflow/render/advisories_test.go` and `internal/config/platform_hint_forms_test.go`, the golden of `internal/instinit`, the vet tests of `internal/cmd/module`, and `TestE2E_ModTidy_PinsCoreFromRegistry` and `TestE2E_ModTidy_RegistryFlagRoutesResolution` guard the behaviour of resolution, reports, vet and tidy on made values. The two skew tests guard the scenario "A skew test skips while no older build exists".
- S2: `TestResolveTarget` and `TestRunControllerInstall_ResolvesThroughAMirrorOnly` guard the default install at the pin; `TestPlanCRDsOnly_RefusesCRDsOfANewerModuleVersion` guards "CRDs-only install does not replace the CRDs of a newer module version".
- No break check ran for them: each is an existing test whose assertions did not change, only its made values.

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
- Between S1 and S2, `task deps:release-check` was red by design, as the owner accepted (`release-pin: rendering opmodel.dev/modules/opm_controller 0.1.2: ... cannot find package "opmodel.dev/core@v1"`). After S2 it exits 0, and S17 of the full cascade set passes.
- S2: red check as above. Test lock against `006b513f`: no test file differs. At the code commit (session): `task test:unit` exit 0 (34 packages ok); the e2e suite exit 0 (48 passed, 6 skipped); `task deps:release-check` exit 0; `CASCADE_TEST_SET=offline task -x deps:cascade:test` exit 0 (14 PASS); `task check:commit` exit 0 (`0 issues.`, 70 passed). The first code writer's `task test:unit` exited 1 on the disputed test above.
- S3: red check as above. Test lock against `9e5bf004`: no test file differs. Code writer: `task fmt:check`, `task vet`, `task lint` (`0 issues.`), `task openspec:check`, `task test:unit`, the e2e suite, `task deps:release-check`, `task cascade:wiring:check` (`cascade wiring: ok, .github 7069e467... (.github main)`), `task workflows:scan:test` (32 cases passed), `task workflows:scan` (no findings), each exit 0. At the code commit (session): `task test:unit` exit 0; the e2e suite exit 0 (48 passed, 6 skipped); the full cascade set exit 0 (22 PASS); `task check:commit` exit 0.
- After the docs commit: `task check:commit` exit 0 on the same tree just before the commit; `task test:unit` exit 0; the e2e suite exit 0 (48 passed, 6 skipped).
- Not run: the cluster tests and the integration programs. The plan runs them only in the required check `E2E (kind, embedded operator)` of the pull request (tasks.md, section 2), and the build machine holds no cluster of the build's. So the scenario "The cluster check installs the pinned module" is proven only by that check, after the push.
- Failed checks: the first S2 code writer's unit run (the disputed test). None of the red check, the test lock or the check command failed.
- Tools: `GOTOOLCHAIN=go1.26.10`; golangci-lint 2.11.4 (the version of `.golangci-lint-version`) first on `PATH`; `cue` v0.17.1; zizmor 1.33.1; Task 3.52.0.
- The build's registry in the second run: `registry:2`, container `9aefcfe9faa7` (`cli-move-build-registry2`) on `127.0.0.1:5077`, seeded with the tree's `testing.opmodel.dev` fixtures. It serves verify too, and the session stops and removes it when verify ends.

Project rules: i2c.yaml repo.rules.commit, i2c.yaml repo.rules.release, AGENTS.md ## Text rules

Check command: `task check:commit`, exit 0 at each code commit and at the docs commit

Docs commit: `fe85f40b` `docs: name core 1 in the examples and the cascade key`.

### Answers

None.

## Fix round

Base: main (ranges on `origin/main` `659500a4`). The first verify pass, by a fresh reviewer, ran the verify rules of `openspec/verify.md` and found two warnings, one docs finding and three suggestions.

### Findings and routes

- F1, unasked work and a design divergence (verify.md check 2; OpenSpec Coherence W1). The diff rewords three error messages, in `internal/cmd/module/vet.go` and twice in `internal/cmdutil/publish.go`, from "requires a core v2 schema" to "requires a core schema that defines it", and a comment in `internal/workflow/render/moduleref.go`. No task asks for it, and `design.md` says that no other Go file outside the tests changes. Route: Owner. The old words are false after the move, so the session judges the change worth keeping; only the owner can add it to the plan or ask for it back. Open, with the owner.
- F2, docs check. `docs/site/reference/registry-namespaces.md` said that `opmodel.dev/core` is on "(current line: major v2)". Route: Fix. Fixed in `0d12ce58` `docs(site): name core major 1 in the registry namespaces page`; a search of the other docs found no other stale text of that kind.
- F3, task 3.4 and this report (OpenSpec Completeness and Correctness W2). The full cascade set does not pass against the seeded registry before the merge: S2, S4 and S9 fail on podinfo `v0.1.16`, because `cascade.sh` fixes its own GHCR mapping. The report said they passed. Route: the report sentence is text, fixed in this commit (section The full cascade set). The task claim is an Owner finding: task 3.4 asks for a pass that cannot happen before the merge, by the design of `cascade.sh`. Open, with the owner, who can accept it as known until the merge or change the task.
- S1, S2 and S3 of the OpenSpec report are suggestions with no cited rule: a re-pin branch of `seedCollidingPlatform` in `tests/e2e/instance_build_test.go` that no longer runs, the scenario "No retired-schema imports outside legacy" that names a grep and not imports, and the literals `1.2.0` in two test files that the next core release of library will break. Leads.

### Leads

- The regenerated `internal/controller/crds/platforms.opmodel.dev.yaml` keeps "(enhancement 0010)" in a generated file; the pin tool writes it from opm-controller, and `main` carries the same text.
- The reworded messages of F1 say what is missing but name no fix.
- The literal `"opmodel.dev/core@v1"` stands in about 40 test sites, where `config.DefaultCorePath` exists.
- `references/cascade-wiring.md` counts five `.github` SHA pins; the workflows hold six references in five files, as before the change.

### Checks of the round

Test lock against `64f803da`: no test file differs. `task test:unit` exit 0; the e2e suite exit 0 (48 passed, 6 skipped as before); `task docs:bundle:check` exit 0 (`cli OK (21 pages)`); `task check:commit` exit 0 (70 passed) at `0d12ce58`.

Check command: `task check:commit`, exit 0 at the fix commit

### Answers

The owner's standing answers of the V1 road cover these past-commit findings of the first verify pass. Each is recorded, and none is asked again.

- Answer: past | 65de0493454eeab109b1ace6aa3b0198d3408b0f | keep | commit mixes pin classes (shipped go.mod and templates with test-class examples and hack files), owner's standing answer on mixed pin classes | 2026-12-14T13:00Z
- Answer: past | 65de0493454eeab109b1ace6aa3b0198d3408b0f | keep | commit has no scope, owner's standing answer on a branch commit with no scope | 2026-12-14T13:00Z
- Answer: past | fe85f40b2b166afe84df6827de766c4692911859 | keep | commit has no scope, owner's standing answer on a branch commit with no scope | 2026-12-14T13:00Z
- Answer: past | 42dfc87be40bec7682c503bda716c06448bae7da | keep | scope kernel does not cover the cascade suite, owner's standing answer on branch commit scopes | 2026-12-14T13:00Z
- Answer: past | 42dfc87be40bec7682c503bda716c06448bae7da | keep | a tests commit whose title says what the commit does, owner's standing answer of 2026-12-14 on branch commit titles | 2026-12-14T13:00Z
- Answer: past | 3fca54b74fa7c5c7f4d49f878b81aa5ba0524490 | keep | a tests commit whose title says what the commit does, owner's standing answer of 2026-12-14 on branch commit titles | 2026-12-14T13:00Z
- Answer: past | 09e1e3f7cd2731f3f7e925eabf752d85109b99d5 | keep | a tests commit whose title says what the commit does, owner's standing answer of 2026-12-14 on branch commit titles | 2026-12-14T13:00Z

## Second fix round

### Findings and routes

The second verify pass, by another fresh reviewer, kept F1 and F3 open, added a breach of a written standard on the same three messages (they say what is missing but not how to fix it: `AGENTS.md`, Style; `CONSTITUTION.md`, principle IV), and found two doc texts: `references/cascade-wiring.md` said a `.github` change arrives "only" through a pin pull request, and `openspec/specs/instance-inventory/spec.md` named "core-v2 metadata". The owner's standing answer of stage 1 allows this second round.

- The parent session corrected the text findings in `13146790` `docs(cascade): say that a cascade file change also moves the pin` and `33680e20` `docs(openspec): correct three texts of the plan after verify`: `references/cascade-wiring.md`, task 3.4 and the risk line of the design (the full cascade set runs with an empty CUE cache, and S2, S4 and S9 pass only after the merge), and a new delta spec `specs/instance-inventory/spec.md` with one line in the proposal.
- The three messages (F1 and the breach): route Owner, then fixed in this change by the owner's answer (below).
  - The fact first: `#IdentityPackage`, `#CatalogMemberFQNGate` and `#TraitOptionalGate` are defined in `opmodel.dev/core` `v1.2.0` and in no release of major 1 before it (read in the extracted modules `v1.1.0` and `v1.2.0` of the CUE module cache).
  - Tests first: `5cc0a1f5` `test(publish): cover the fix the core schema refusals name` (Tests-For: verify). `TestModVet_CoreSchemaLacksIdentityPackage` in `internal/cmd/module/vet_test.go` and `TestRunPublish_CoreSchemaLacksADefinition` (three subtests) in `internal/cmdutil/publish_test.go` serve a made `opmodel.dev/core` `v1.2.0` from an in-memory registry with only some of the definitions, and assert exit 1 and the fix-naming text. No new seam. Red check: each failed on the assertion of the new text (`... requires a core schema that defines it" does not contain "... requires opmodel.dev/core v1.2.0 or later; check that the registry serves it"`).
  - Code: `690b58be` `fix(publish): name the core release in the schema refusals`. Each message keeps its first half and ends `<command> requires opmodel.dev/core v1.2.0 or later; check that the registry serves it`. `design.md` and `proposal.md` now name the three messages and the comment in `internal/workflow/render/moduleref.go` as a decision of the owner made at verify. No doc quoted the old text.
- F3, the three network cases until the merge: accepted in the approved plan (proposal, "A check that is not required stays red until the merge", and task 3.4 as the parent session corrected it).

### Checks of the round

Each check ran alone:

- Test lock against `5cc0a1f5`: no test file differs.
- `task test:unit` exit 0 (34 packages ok) and `env -u OPM_CONFIG go test ./tests/e2e/... -count=1 -timeout 25m` exit 0 (48 passed, 6 skipped: the two skew tests, and four tests with no reachable cluster). Both ran against a new registry of the build, `registry:2` as container `dc75f868062a` (`cli-move-build-registry3`) on `127.0.0.1:5078`, seeded with the tree's `testing.opmodel.dev` fixtures only.
- `task check:commit` exit 0 (`0 issues.`, 70 passed) at `690b58be`.
- The code writer's own `task lint` exited 201 with `panic: file requires newer Go version go1.27 (application built with go1.26)`: its shell ran the machine's golangci-lint 2.11.3 without the build's environment. The session's `task check:commit` ran golangci-lint 2.11.4 from the build's environment and passed.

Check command: `task check:commit`, exit 0 at the fix commit of the second round

### Answers

- The owner's answer of 2026-12-14, in the Plannotator Inbox, to the question "Three error messages of the cli changed outside the plan. Which text do they get?": "Keep the rewording and name the fix: "... requires opmodel.dev/core v1.2.0 or later; check that the registry serves it"". This is the answer Fix it in this change, so it writes no record line; `690b58be` carries it out.
- The three network cases S2, S4 and S9 of the full cascade set stay red until the merge: accepted in the approved plan, not a new answer.
