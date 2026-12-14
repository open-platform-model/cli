# The cli on core 1: what a trial move measured

Question: what breaks when the cli takes the library release whose kernel is on core 1.2.0, how does each pin move without a hand edit, and what must wait for the controller's install module?

Answer in one line: no Go code outside the tests and one constant changes, every pin moves with the `cue` module commands and the repo's own task, and only the controller pin, the cluster tests and one cascade scenario wait for an install module on core 1.

## Setup

- A scratch clone of the cli at `main` (`659500a4`), outside every worktree. Nothing was published to any registry, and no cluster was touched.
- Tools: Go 1.26.10, `cue` v0.17.1, the resolver of the org workflow repo at `ab6d03ca`.
- Registry mapping: `testing.opmodel.dev` and `opmodel.dev` both read from GHCR.
- Two binaries: `main` (kernel on core 2) and the trial (kernel on core 1).
- Date: 2026-12-14. Library `v1.0.0-beta.11`, core `v1.2.0` and catalog `v4.9.0` are published. No install module on core 1 is published: the newest is `0.1.2`.

## 1. The Go code needs one constant

`go get github.com/open-platform-model/library@v1.0.0-beta.11` and `go mod tidy` change `go.mod` and `go.sum`, and `go build ./...` passes with no other edit. The core major of the kernel, of each generated platform and of each instance comes from library. The one Go value outside the tests that names the core major is `config.DefaultCorePath` in `internal/config/templates.go`. `cmdutil.CoreMajor` derives the major from library's `schema.DefaultSchemaVersion()`.

With only the library moved, 30 tests in five packages fail, each on `cannot find module providing package opmodel.dev/core@v1` or on a platform that no longer builds: the trees still import core 2.

## 2. Every module file crosses with the `cue` module commands

- The import text `opmodel.dev/core@v2` became `opmodel.dev/core@v1` in 36 files that are no module file (CUE sources, Go test text, the three cascade scripts).
- `cue mod get opmodel.dev/core@v1.2.0 opmodel.dev/catalogs/opm@v4.9.0` and `cue mod tidy` passed in the nine module directories that pin both, and in the two consumers of the podinfo fixture. `cue mod get opmodel.dev/core@v1.2.0` and `cue mod tidy` passed in the three directories that pin core alone.
- Each of the twelve module files then holds `opmodel.dev/core@v1` at `v1.2.0` and no core 2. The two consumers (`examples`, `tests/e2e/testdata/controller-owned`) hold both core majors, because the podinfo release that they pin is on core 2.

## 3. The cascade task after the crossing

With the core key `opmodel.dev/core@v1` in `cascade.sh`, `pins.sh` and `test.sh`, and with `.cascade-hold` removed, `CASCADE_ALLOW_DIRTY=1 task -x deps:cascade` exits 0 with no warning:

```text
cascade: library v1.0.0-beta.11 (current)
cascade: opm-controller module v0.1.2 (current)
cascade: opm catalog v4.9.0 (current)
cascade: hack/kind-platform.yaml: 4.8.0 -> 4.9.0
Set module version 1.0.6 -> 1.0.7   (three templates)
Set module version 0.1.15 -> 0.1.16 (podinfo)
```

It also moved the podinfo pin of both consumers to `v0.1.16`. A second run exits 3. The pin report prints five rows, the last one `opmodel.dev/core@v1  core  shipped  v1.2.0`.

The planned files are in `cascade/`: `cascade-files.patch` and its results `*.planned`. Their sha256:

| File | sha256 |
| --- | --- |
| `.tasks/cascade/cascade.sh` | `c86465a7094a2623b4b320f09998dae3de1296ed4876d9074aa047095f9505af` |
| `.tasks/cascade/pins.sh` | `ff8aa759875a05499c6fab2a583918cd962ab8efefa356d44cacce165593d99f` |
| `.tasks/cascade/classes` | `4a0a74ffea8d3415b2edcb634ab143a7d84011bc7da0eecf39f3d66536d0e528` (no change) |

The org workflow repo records these three files for this repo. Its copy of the pin reader, `pins_cli`, holds the core key in one line with two texts.

## 4. The cascade suite

- Offline set, with the suite's made versions on major 1 (`v1.99.0`, `v1.0.0-alpha.1`) and the older cores `v1.1.0` and `v1.1.0-alpha.1`: exit 0, 14 PASS.
- Full set: 15 PASS and four failures.
  - S2, S4 and S9 fail on `testing.opmodel.dev/modules/cli/podinfo@v0.1.16: module not found`. They resolve the tree's fixture from GHCR, which holds it only after the merge to `main`.
  - S17 fails on `controller-pin: rendering opmodel.dev/modules/opm_controller 0.1.2: ... cannot find module providing package opmodel.dev/core@v1`. The pin lane renders the install module with the kernel of the tree.
- Published core releases of major 1: `v1.0.0-alpha.1`, `v1.0.0-alpha.2`, `v1.0.0-alpha.3`, `v1.1.0-alpha.1`, `v1.1.0`, `v1.2.0`. No catalog release older than 4.9.0 pins core at major 1, so the `pin-of` rows of `older.tsv` are stub rows after the move.

## 5. A cli on core 1 does not render the pinned install module

`opm module build opmodel.dev/modules/opm_controller --version 0.1.2 --name opm-controller -n opm-system`:

| Binary | Result |
| --- | --- |
| `main` | exit 0, 22 objects, sha256 `fe111d899272d899b7f265b0a3f4df53a3230bfa8ab812f10968aebaf9aa798a` |
| trial | exit 2, `import failed ... opm-synth-instance ... instance.cue:4:2` |

`opm controller install` renders the pinned module in the same way, and so do `task controller:pin` and the pin lane of the cascade task. So the controller pin, the cluster tests and S17 need an install module on core 1 in the registry.

The release pin check (`.github/scripts/release-pin-check.sh`) on the moved tree, with the pin still on `0.1.2`, exits 1:

```text
docs-pins: ok, a docs bundle exists for core 1.2.0, library 1.0.0-beta.11, opm-controller 1.0.0-beta.10
release-pin: rendering opmodel.dev/modules/opm_controller 0.1.2: Kernel.SynthesizeInstance: ... import failed
```

So the docs bundles of core 1.2.0 and library 1.0.0-beta.11 exist, and the release pull request of the cli would be red while the pin names a module on core 2.

## 5a. The pinned commit of the org workflow repo

The workflows of the cli pin the org workflow repo at `70abeb08`. Its `main` is two commits ahead: "accept core at major 1" and "follow library to core at major 1". The trial ran the cascade task with the resolver of that `main` (`ab6d03ca`). `wiring-check.sh` has the same bytes at both commits. The cli holds six references to the org workflow repo, in five workflow files.

The receiver of the org workflow repo refuses to publish a bot pull request when a recorded file on the receiver's `main` differs from its record at the pinned commit (`check_mirror` in `wiring/receive-publish.sh`), and a daily job of the org workflow repo reports the same difference (`mirror-drift.sh`).

## 6. The unit tests on the moved tree

After the test literals moved to major 1, `go test ./internal/... ./pkg/... ./hack/...` gives 32 packages `ok` and two failures. Both load a consumer of the podinfo fixture and fail on the unpublished `podinfo@v0.1.16`: `TestInstanceBuild_UnreachableClusterFallsBackToDeps` and `TestResolveInstanceArg_RegistryBackedInstancePackage`. They need the fixture in a registry, which the trial did not make.

What the test moves were:

- A made core version beside the key `opmodel.dev/core@v1` must be on major 1, or CUE refuses the pair (`mismatched major version suffix`): `v1.0.0-alpha.6` for an older core, `v1.99.0` for a newer one.
- `TestPlatformCheck_CoreWithoutTheInventoryNamesTheRelease` passes with core `v1.1.0` and the release `1.2.0`.
- `TestPlatformCheck_CoreWithoutTheComparableReportNamesTheRelease` and `TestPlatformCheck_CoreWithoutTheProviderCountNamesTheRelease` cannot run on major 1. Core 1.1.0 holds the schema of the old generation, so their platform with catalogs does not build (`_container.metadata.fqn: invalid value`), and no release of major 1 holds the inventory without these two reports.
- `hack/docskit-dump` parses any core major. Its test needs no change.

## 7. The older-core refusal through a render

`opm module build templates/minimal --platform <dir>`, where the platform pins `opmodel.dev/core@v1` at `v1.1.0`:

```text
ERRO render failed: render refused before staging: platform "older-core" carries no "providedBy" (core derives it from release 1.2.0 on): re-pin opmodel.dev/core in the platform module to v1.2.0 or later

Hint: the platform module at <dir> pins a core release older than this opm reads: run 'cue mod get opmodel.dev/core@v1.2.0' in <dir>
```

Exit 2. So the e2e test of this refusal keeps every assertion with core `v1.1.0`.

## 8. The record: the renders before and after

`opm module build <dir>` with the `main` binary on `main`, and with the trial binary on the moved tree:

| Module | Before | After | Difference |
| --- | --- | --- | --- |
| `tests/integration/module-apply/testdata` | `1200b8d4…e910` | `1200b8d4…e910` | none, 3 objects |
| `tests/fixtures/modules/podinfo` | `bbf282b8…abfb` | `445b8f1b…ad35` | 2 lines, each the label `module.opmodel.dev/version` |
| `templates/minimal` | `1a08b9fc…4794` | `f0a12f5a…ea78` | 1 line, the same label |
| `templates/standard` | `1dd112d1…ca0c` | `f0417763…98e8` | 2 lines, the same label |
| `templates/advanced` | `c16b3c50…b936` | `57ca82e8…213c4b` | 12 lines: the same label 8 times and `app.kubernetes.io/version` 4 times |

Every changed line holds the module's own version, which the cascade task advanced by one patch. No other byte differs.

## 9. The publish gates as a dry run

- `hack/fixtures.sh check` with the trial binary: exit 0. The podinfo fixture passes every publish gate at `v0.1.16`.
- `opm module publish templates/<name> --dry-run` with the trial binary: GO for each of the three templates at `v1.0.7`.
- After both, GHCR still holds the templates at `v1.0.6` and podinfo at `v0.1.15` as their newest versions.

## 10. A published module with no version selector

`opm module build opmodel.dev/modules/web_app`:

| Binary | Result |
| --- | --- |
| `main` | `Resolved ... -> v1 1.0.6 (highest major on core v2)`, renders |
| trial | `Resolved ... -> v0 0.1.1 (highest major on core v1)`, `skipped v1: requires core v2`, then `render failed error="identity mismatch at path ..."` |

With `--version 1.0.6` the trial binary prints `Resolved ... -> v1 1.0.6 (pinned)` and then fails with `import failed ... opm-synth-instance ... instance.cue:4:2`, exit 2.

The walk does what its spec says. Until a module has a release on core 1.2.0, no release of it renders with a cli on core 1. With no version, the walk passes its newest major and takes a release of the old generation, so the error names an identity mismatch and not the cause.

## 11. A cli on core 1 with something on core 2

All with the trial binary, or with a binary of `main` plus the new library alone.

| Input | Result |
| --- | --- |
| `opm module build` of a module that is still on core 2 | exit 2, `import failed ... opm-synth-instance ... instance.cue:4:2` |
| `opm platform check` of a platform directory that is wholly on core 2 (core `v2.0.0-beta.4`, catalog `v4.8.0`) | exit 0, the report is printed |
| `opm module build templates/minimal --platform <dir>`, the directory wholly on core 2 | exit 0, the skew warning `module requires v4.9.0, platform carries v4.8.0`, and the same bytes as the render against the platform on core 1 |
| The same, the directory on core `v1.2.0` with catalog `v4.8.0` | exit 2, `output is not concrete` in the deployment transformer, and no skew warning |
| The same, the directory on core `v1.2.0` with catalog `v4.0.0` | exit 1, the platform does not build: `#catalog.provides: field not allowed` |
| `opm platform check` of a platform on a core 2 prerelease with no inventory, or with no `comparable` report | exit 2, the older-core refusal, which names release `1.2.0` and `cue mod get opmodel.dev/core@v1.2.0` |

So an older catalog for the skew tests exists only as a platform that is wholly on core 2. That pairing, a platform on core 2 under a kernel on core 1, is what library's planned plain refusal ends.

## 12. The record of the build: the renders of the built branch

`opm module build <dir>` with the cli of `main` on `main`, and with the cli of the built branch on the built branch. Each side resolves the module's dependencies from its own tree.

| Side | Commit | Library | Core | Catalog |
| --- | --- | --- | --- | --- |
| `main` | `659500a4` | `v1.0.0-beta.10` | `v2.0.0-beta.4` | `v4.8.0` |
| built branch | the working tree of the built change | `v1.0.0-beta.11` | `v1.2.0` | `v4.9.0` |

The `main` side resolved every dependency from GHCR. The built side resolved `testing.opmodel.dev` from a registry seeded from the tree's fixtures, and everything else from GHCR. All ten renders exit 0.

| Module | `main` | Built branch | Difference |
| --- | --- | --- | --- |
| `tests/integration/module-apply/testdata` | `1200b8d4b01abd25eb659da636e000e90b8e8f698a445556e326811dce71e910` | `1200b8d4b01abd25eb659da636e000e90b8e8f698a445556e326811dce71e910` | none |
| `tests/fixtures/modules/podinfo` | `bbf282b8000aa6a63790f65a3fa3615d5bc24a917feb5269125568ba39ceabfb` | `445b8f1b0bb377af45a5f8bf6a79855ca33ec033d23d2c455e8e452fa39aad35` | 2 lines |
| `templates/minimal` | `1a08b9fcfb39e7d011f19e7476865af737c73516e68d86d4fa02bbef596d4794` | `f0a12f5a5b1b3abce2d86dcd956b28ec92db76fdffdd904b12c0aeda9fc9ea78` | 1 line |
| `templates/standard` | `1dd112d1d439446a0b7cdee07eb7ee5d277382dd16c05e096a5171d6535cca0c` | `f041776366324fac1324750eff31c30fe70c32be971de83fe5e206d1657098e8` | 2 lines |
| `templates/advanced` | `c16b3c50b0af42200e468e7977da7d568c08aa1d61627cfb41a53155b3dab936` | `57ca82e8dcadea953c6e058f2289789a5aadf9a664e7fa408291018a5e213c4b` | 12 lines |

The lines that differ, as `main` then the built branch:

- `tests/fixtures/modules/podinfo`: `module.opmodel.dev/version: 0.1.15` becomes `0.1.16`, on 2 lines.
- `templates/minimal`: `module.opmodel.dev/version: 1.0.6` becomes `1.0.7`, on 1 line.
- `templates/standard`: the same label, `1.0.6` becomes `1.0.7`, on 2 lines.
- `templates/advanced`: the same label, `1.0.6` becomes `1.0.7`, on 8 lines, and `app.kubernetes.io/version: 1.0.6` becomes `1.0.7`, on 4 lines.

Every line that differs holds the module's own version, which the cascade task advanced by one patch. No other byte differs, and the four hashes of the changed renders are the same as in section 8.

## Not measured

- The step that writes the two consumers' module files from a registry that holds `podinfo@v0.1.16` (`hack/fixtures.sh seed`, then `consumers` with `FIX=1`). A hand edit stood in for it in the scratch clone.
- The e2e suite and the render-parity program: 17 e2e tests fail in the scratch clone on the unpublished fixture, and none of them was run against a seeded registry.
- Everything that needs a cluster: `task cluster:controller`, the integration programs, the controller tests of the e2e suite.
- `task controller:pin` with an install module on core 1, and S17 after it.
- S2, S4 and S9 of the cascade suite after the fixture is published.
- The two skew tests of the e2e suite themselves: section 11 used `templates/minimal` in their place, because the test loads a consumer of the unpublished fixture.
- Whether the cascade receiver on `main` fails between the release of an install module on core 1 and the merge of the move. It is expected, because the pin tool of `main` has a kernel on core 2.
- Whether the three network scenarios of the cascade suite pass with the mapping of a seeded registry.
