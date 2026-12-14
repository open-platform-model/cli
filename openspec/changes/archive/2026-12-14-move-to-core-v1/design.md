# Design

## Context

The cli requires library `v1.0.0-beta.10`, whose kernel is on `opmodel.dev/core@v2.0.0-beta.4`. Fourteen tracked module files pin core 2: the three templates, the dev platform, the podinfo fixture, its two consumers and seven test modules. Eleven of them also pin catalog `v4.8.0`, and `.cascade-hold` keeps that pin there until this repo moves to core 1.

Core 1.2.0, catalog 4.9.0 and library `v1.0.0-beta.11`, whose kernel is on core 1.2.0, are released. The controller moves before the cli. The cli pins the controller's install module, and a cli on core 1 renders only an install module that is built on core 1. So the cli is the last repo of this stage: it needs the controller's release and the install module that follows it.

The cli takes its core major from library. One Go value outside the tests names the core major: the constant `DefaultCorePath`. Three error messages also name the core release `opmodel.dev/core` `v1.2.0`.

## Goals / Non-Goals

**Goals:**

- The cli builds on the library release on core 1.2.0, and every tracked module file is on core 1.2.0 and catalog 4.9.0.
- No pin is edited by hand, and the rendered objects do not change.
- The cascade task and its pin report work under the new core key, and the hold ends.
- `opm controller install` installs a controller that is built on core 1.
- Every `main` on the way stays green.

**Non-Goals:**

- A plain refusal for a tool and a catalog on different core majors. It is a change of its own in library, before the 1.0.0 releases.
- A change of the walk that selects the major of a published module.
- The catalog's pin of the new cli, the move of the module fleets, and the 1.0.0 release.
- The partner change in the org workflow repo. This design says what it must hold; it is planned there.
- The `Cascade task (network)` workflow. It resolves the tree's fixture from GHCR and stays as it is.

## Research & Decisions

The decisions stand in `decisions.md`. This section holds what the research found. It comes from one trial move of a scratch copy of this repo: `evidence/01-cli-on-core-v1/README.md`.

### The kernel on core 1 with today's trees

**Context**: Does any Go code change, and what fails when only library moves?
**Explored**: `go get` of library `v1.0.0-beta.11` on `main`, then the unit suites.
**Finding**: The build passes with no edit. Thirty tests in five packages fail, each because a tree still imports core 2. The core major reaches the cli through library only.

### How the pins move

**Context**: The cascade task stops on a module file that holds no dependency under its core key, and a pin may not be edited by hand.
**Explored**: The crossing with `cue mod get` and `cue mod tidy` in each of the 14 module directories, then one run of the cascade task with the new key.
**Finding**: Every module file crosses with the two `cue` commands, and each changes only its key and its versions. The task then exits 0 with no warning: it advances the three templates and the podinfo fixture by one patch version and moves `hack/kind-platform.yaml` to catalog 4.9.0. A second run exits 3. The two consumers of the podinfo fixture keep a core 2 block until the fixture script writes their files from a registry that holds the new fixture version.

### The pinned install module

**Context**: `opm controller install`, `task controller:pin`, the release pin check and the cascade task each render the pinned controller module with the kernel of the tree.
**Explored**: The render of install module `0.1.2` with the cli of `main` and with the trial cli, and the release pin check on the moved tree.
**Finding**: The cli of `main` renders it (22 objects). The trial cli fails with `import failed` at the instance that it makes, and the release pin check fails on the same render. So the pin must name an install module that is built on core 1, and none is published yet.

### The same objects before and after

**Context**: The move must not change what a user's module renders to.
**Explored**: The render of five local modules with the cli of `main` on `main` and with the trial cli on the moved tree.
**Finding**: The module-apply test module renders to equal bytes. The three templates and the podinfo fixture differ only in the lines that hold the module's own version, which the cascade task advanced.

### The tests that need something older

**Context**: Three tests of `opm platform check`, one e2e test and the cascade suite pin a core 2 prerelease as an older core, and two e2e tests pin catalog `v4.0.0` as an older catalog.
**Explored**: Core `v1.1.0` as the older core, and three candidates for an older catalog.
**Finding**: A bare platform on core `v1.1.0` is refused with the release `1.2.0` and the re-pin command, in `opm platform check` and in a render. A platform with catalogs on core `v1.1.0` does not build, so core major 1 has no release that holds the contract inventory without a later report. A platform on core 1 with catalog `v4.8.0` fails in the render, and one with catalog `v4.0.0` does not build. A platform that is wholly on core 2 renders a module on core 1 with the skew warning, but that pairing is what library's planned plain refusal ends.

### The walk of a published module

**Context**: With no version selector, a command walks the majors of a published module and takes the first one on the cli's core major.
**Explored**: `opm module build opmodel.dev/modules/web_app` with both builds of the cli.
**Finding**: The cli of `main` takes `v1 1.0.6`. The trial cli passes `v1` (`requires core v2`), takes `v0 0.1.1` and fails with an identity error. The walk does what its spec says; the published fleet has no release on core 1.2.0 yet.

## Decisions

The decisions of this change stand in `decisions.md`.

## The form in files

### The Go constant

```go
// internal/config/templates.go
const DefaultCorePath = "opmodel.dev/core@v1"
```

Three error messages outside the tests change as well: the refusal of a core schema that lacks `#IdentityPackage` in `opm module vet` and `opm module publish`, and the refusal of one that lacks `#CatalogMemberFQNGate` or `#TraitOptionalGate` in `opm catalog publish`. They named core 2. They now name `opmodel.dev/core` `v1.2.0` or later and tell the user to check that the registry serves it. A comment in `internal/workflow/render/moduleref.go` also changed from core 2 to core 1. This is a decision of the owner, made at verify on 2026-12-14. No other Go file outside the tests changes. `cmdutil.CoreMajor` derives the major from library's `schema.DefaultSchemaVersion()`, and `internal/modref`, `internal/cmd/instance` and `internal/cmdutil` hold the major-free path `opmodel.dev/core`.

### The cascade files

The build applies `evidence/01-cli-on-core-v1/cascade/cascade-files.patch` byte for byte. The results are the `*.planned` files beside it.

| File | sha256 after the change |
| --- | --- |
| `.tasks/cascade/cascade.sh` | `c86465a7094a2623b4b320f09998dae3de1296ed4876d9074aa047095f9505af` |
| `.tasks/cascade/pins.sh` | `ff8aa759875a05499c6fab2a583918cd962ab8efefa356d44cacce165593d99f` |
| `.tasks/cascade/classes` | `4a0a74ffea8d3415b2edcb634ab143a7d84011bc7da0eecf39f3d66536d0e528` (no change) |

- `cascade.sh` changes one line: `CORE=opmodel.dev/core@v1`.
- `pins.sh` changes one line: the key that it searches in `templates/minimal/cue.mod/module.cue` and the key of the row that it prints.
- `test.sh` takes the new key, the made versions `v1.99.0` (a core ahead) and `v1.0.0-alpha.1` (a core behind), and two patterns on `core@v1`.
- `testdata/older.tsv` names the published cores `v1.1.0` and `v1.1.0-alpha.1` as the older ones. Its two rows that pair an older catalog with a core are stub rows after the move, because every catalog before 4.9.0 pins core 2. Its header says so.
- `testdata/s1-calls.txt` takes the new key in two lines.

The org workflow repo records the first three files. The suite files have no record.

### The order of the pin moves

The order is fixed, because each step needs the one before it.

1. The Go dependency: `go get` of the library release, then `go mod tidy`.
2. The import text `opmodel.dev/core@v2` becomes `opmodel.dev/core@v1` in every CUE source file of the templates, the dev platform, the fixtures, the examples and the test modules. No `cue.mod/module.cue` is edited.
3. `cue mod get opmodel.dev/core@v1.2.0 opmodel.dev/catalogs/opm@v4.9.0` and `cue mod tidy` in each of the 11 module directories that pin the catalog. `cue mod get opmodel.dev/core@v1.2.0` and `cue mod tidy` in the three that pin core alone.
4. `.cascade-hold` is removed, the cascade files take the patch, and `.cascade-frozen` takes `evidence/01-cli-on-core-v1/cascade/cascade-frozen.planned`.
5. One run of `CASCADE_ALLOW_DIRTY=1 task -x deps:cascade`, with the resolver of the org workflow repo's `main`. The commit that the workflows pin today is older than the one that accepts core at major 1.
6. The consumers: a local registry takes the tree's fixtures (`hack/fixtures.sh seed`), and `hack/fixtures.sh consumers` with `FIX=1` writes the two module files from it. The registry holds `testing.opmodel.dev` only, runs on a port of its own on the build machine, and is stopped when the build ends. Nothing is published under `opmodel.dev`.

### The tests

| Test | After the move |
| --- | --- |
| Module text that a test writes (`eval`, `vet`, `registry`, `kernel`, `platform`, `cueedit`, `instinit`, `instance_deps`, `unset_values`, `instance_init`, `mod_tidy`) | Imports and keys on `opmodel.dev/core@v1` |
| Made core versions beside the core key (`generate`, `moduledeps`, `resolve`, `advisories`, `platform_hint_forms`) | On major 1: `v1.0.0-alpha.6` for an older core, `v1.99.0` for a newer one. CUE refuses a version of another major under the key |
| `TestPlatformCheck_CoreWithoutTheInventoryNamesTheRelease` | The platform pins core `v1.1.0`; the release is `1.2.0` |
| `TestPlatformCheck_CoreWithoutTheComparableReportNamesTheRelease`, `TestPlatformCheck_CoreWithoutTheProviderCountNamesTheRelease` | Removed, with their requirement text. Library proves the refusal for each field on made values |
| The collision tests of `check_test.go` and of the e2e suite | Their floor is core `v1.2.0`, the pin of the tree, so they pin nothing old |
| `TestE2E_InstanceBuild_OlderCorePlatformIsARepin` | The platform pins `opmodel.dev/core@v1` at `v1.1.0`; the message names `providedBy` and `1.2.0` |
| `TestE2E_InstanceBuild_SkewWarnsByDefault`, `TestE2E_InstanceBuild_SkewRefusedByConfig` | The older build is `v4.9.0`. While the examples pin a build that is not newer, each skips with the reason |
| `TestE2E_ModBuild_PublishedModuleWithoutVersion`, and the report examples of `internal/modref` | The report says `highest major on core v1` |
| `TestRender_Golden` of `internal/instinit` | Feeds `opmodel.dev/core@v1` at `v1.1.0` and expects that text |
| `hack/docskit-dump` | No change: it parses any core major |

### The frozen-pins file

`.cascade-frozen` keeps its three entries under the key `opmodel.dev/core@v1`: the e2e build test (core `v1.1.0` and the catalog build of the skew tests), the platform check test (core `v1.1.0`) and the golden of `internal/instinit`. The planned file is `evidence/01-cli-on-core-v1/cascade/cascade-frozen.planned`.

### The breaking note

The pull request title is `feat!: build the cli on core 1.2.0`. Its body carries the note that `proposal.md` lists under "What a consumer must change", as `BREAKING CHANGE` text.

### The partner change in the org workflow repo

It merges shortly before this change. It touches `wiring/lib.sh`, so the pin rule of that repo asks for a trial repo: this repo, whose first live runs are watched. Its content:

- **The copy of the pin reader** (`pins_cli` in `.github/scripts/cascade/wiring/lib.sh`). One line with two texts changes from `opmodel.dev/core@v2` to `opmodel.dev/core@v1`: the key that the copy searches in `templates/minimal/cue.mod/module.cue`, and the key of the row that it prints. After the move the copy prints `opmodel.dev/core@v1`, `core`, `shipped`, `v1.2.0`, as `.tasks/cascade/pins.sh` does. The other four rows stay. For a commit that is still on core 2 the copy prints no core row.
- **The rows of the table** (`mirror_sources`, receiver `cli`): `.tasks/cascade/pins.sh` takes `ff8aa759875a05499c6fab2a583918cd962ab8efefa356d44cacce165593d99f`, and `.tasks/cascade/cascade.sh` takes `c86465a7094a2623b4b320f09998dae3de1296ed4876d9074aa047095f9505af`. The row of `classes` stays.
- **The allow-list** (`publish_paths`, receiver `cli`) stays: the task writes the same paths.
- **The mirror case**, as for the catalog and for library: byte copies of the three recorded files under `wiring/test/receivers/cli/` (`pins.sh.copy`, `classes.copy`, `cascade.sh.copy`). `pins.sh.copy` and `cascade.sh.copy` are the planned files of this change; `classes.copy` is the file of `main` today. The case proves each recorded sha256 against its copy, and runs this repo's reader beside the mirror on the same commits.

The build holds the two files to the planned bytes with a sha256 check. When a review changes them, the rows of the partner change follow before either merges. Between the two merges the receiver of this repo refuses nothing, because this repo still pins the old commit; only the daily drift check of the org workflow repo is red, so the two merges are kept close.

### The order across the controller, its install module and the cli

1. The controller's move merges, and the controller releases. The bot opens the image pull request of the install module, which merges. The install module then releases on core 1, with that controller, and the controller's docs bundle is published.
2. The second slice of this change pins that install module with `task controller:pin`.
3. The partner change merges in the org workflow repo, and the third slice pins its merge commit.
4. This change merges in one squash commit. The podinfo fixture reaches GHCR on the merge, and the release publishes the three templates.
5. The cli releases as 1.0.0-beta.15.
6. The catalog pins that cli as its release tool, and library releases one more beta. Both are outside this change.

### What waits

| Needs | Who waits |
| --- | --- |
| Nothing that is not published today | The first slice: the kernel, the module files, the tests, the cascade files, the record and the docs |
| The install module on core 1 in the registry, and a docs bundle of its controller release | The second slice, the release pin check, the required check `E2E (kind, embedded operator)`, and the pin scenario of the cascade suite |
| The merge commit of the partner change | The third slice |
| The merge of this change | Three network scenarios of the cascade suite, which resolve the podinfo fixture from GHCR |

The first slice ends green under the gates that need no cluster and no install module. It does not leave `main` releasable by itself, and it never reaches `main` by itself: the three slices ship in one pull request. This is an exception to the repo's rule for a task section, and a move across a core major forces it, because the kernel and the pinned controller module are true only together.

## Risks / Trade-offs

- Until a published module has a release on core 1.2.0, no release of it renders with this cli. A user who names no version then gets an old release and an identity error that does not name the cause. The breaking note says both.
- The pull request stays open until the controller has released and its install module is published. `main` and the catalog can move under it; the bot's pull request that bumps library alone stays open beside it.
- Between the release of the install module on core 1 and the merge of this change, the cascade receiver of this repo is expected to fail on `main`: its pin tool has a kernel on core 2 and cannot render that module. Not measured.
- `Cascade task (network)`, which is not required, is red on the pull request until the merge, because GHCR holds the new podinfo fixture only after it. The build measured the same three scenarios (S2, S4 and S9) on the build machine: with an empty CUE cache they fail there too, because `.tasks/cascade/cascade.sh` sets its own GHCR mapping and never reads the seeded registry. The other scenarios of the full set pass.
- After two check tests are gone, only library proves that a platform without the `comparable` report or the provider count is refused.
- The two skew tests skip until a catalog release after 4.9.0 is pinned by the examples.
- The cluster tests and the integration programs do not run in the build: the build machine holds a cluster that is not the build's. The checks of the pull request run them.
- The first slice is large: the kernel, 14 module files and the tests are true only together.
- The record covers five modules. A transformer that none of them uses could render differently, and the record would not show it.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| Kernel on core 1 | The commands of the cli, in the unit suites (`task test:unit`) and in the e2e suite that runs the built binary, with no cluster | A render that fails on core 1, a generated platform or an instance on another core, an older-core refusal that names another release, a walk that names another core major | The equality with the render before the move; a run in a cluster, which the checks of the pull request prove | GHCR: the real registry, for `opmodel.dev`. The seeded local registry, for the `testing.opmodel.dev` fixtures |
| Templates and fixtures on core 1 | The fixture script and the publish command of the tree's cli: `hack/fixtures.sh check`, `seed` and `consumers` (`task test:fixtures`), and `opm module publish --dry-run` for each template | A fixture or a template that the cli of the tree refuses to publish, a changed fixture with no new version, a consumer that pins something else than `cue` resolves, a render of the fixture that differs between the two render paths | The publish to GHCR, which runs on the merge and on the release | GHCR: the real registry, read only. The local registry: a real registry on the build machine, for `testing.opmodel.dev` only |
| Controller pin | The release pin check (`task deps:release-check`), which renders the pinned module with the kernel of the tree, and `opm controller install` in the check `E2E (kind, embedded operator)` | A pinned module that the kernel of the tree does not render, a recorded controller version out of step, embedded CRD manifests that differ from the render, a controller that does not become ready | A local run of the cluster tests: the cluster check of the pull request is the proof | GHCR: the real registry, with the install module on core 1. The kind cluster of the check: real |
| Cascade task and pin report | The command `task -x deps:cascade` and the script `.tasks/cascade/pins.sh`, run by the suite `task -x deps:cascade:test`, and `task cascade:wiring:check` | A wrong core key, a pin report under the old key, a hold that stays, a pinned commit of the org workflow repo that does not record the tree's cascade files | On the pull request, the three network scenarios that resolve the tree's podinfo fixture from GHCR | The resolver of the org workflow repo: a stub in the offline set, the real one in the full set |
| Record of the move | Not proven by a test | Nothing after the move: the comparison is made on the trial and again on the built branch, and kept in the change | A lasting test would hold files that change with every catalog release and with every version advance of a template. A transformer that none of the five modules uses could render differently | GHCR: the real registry, read only |
| Docs | Not proven by a test | A broken docs bundle (`task docs:bundle:check`) | The words of the docs: verify reads the docs list. No page of the site names a core version | None |

## Interface sheet

Settled at Program design.

### Kernel on core 1

- Names: the commands `opm module build`, `vet` and `apply`, `opm instance build`, `vet`, `apply` and `init`, and `opm platform check`, with their flags as they are.
- A caller must know: every render, every generated platform and every instance is on `opmodel.dev/core@v1`. A module needs core at major 1 in its dependency list, through its own imports or through a catalog on core 1; without it the render fails at the import of core and exits 2. A platform module on a core older than `1.2.0` is refused as a validation failure (exit 2) with the missing field, the release `1.2.0` and the command `cue mod get opmodel.dev/core@<version>`. With no version selector, a published module resolves to its newest major whose release names core 1, and each passed major is reported on standard error. The rendered objects of a module on core 1 equal those before the move.
- Hidden: which library release carries the kernel, and how the platform module is generated.

### Templates and fixtures on core 1

- Commands: `hack/fixtures.sh check` (the publish gates as a dry run, and "changed implies bumped" against `BASE_REF`), `hack/fixtures.sh seed` (publishes the tree's fixtures into the local registry that `CUE_REGISTRY` maps `testing.opmodel.dev` to; it refuses a GHCR mapping), `hack/fixtures.sh consumers <dir>...` (checks each consumer against what `cue` resolves; `FIX=1` writes the resolved file), `task test:fixtures` (all three, then the render parity program; `MIXED_CUE_REGISTRY` names the mapping), and `opm module publish <dir> --dry-run`.
- A caller must know: each template and the podinfo fixture imports `opmodel.dev/core@v1`, pins core `v1.2.0` and catalog `v4.9.0`, and carries one version that is new in the change. Each consumer pins the new fixture version and no core 2. A check exits 0 when it passes; a publish that is refused exits 2.
- Hidden: the identity package of each module, which the version command writes.

### Controller pin

- Names: `internal/controller/pin.go` with `PinnedModuleVersion` and `PinnedControllerVersion`, the embedded CRD manifests under `internal/controller/crds/`, and the command `opm controller install`.
- Commands: `task controller:pin VERSION=<module version>`, the only writer of the pin and the manifests; `task deps:release-check`, which exits 0 when the pin is served, records the controller that the module deploys, and renders to the embedded manifests.
- A caller must know: the pinned module is built on core 1 and deploys a controller that is built on core 1. A cli on core 2 does not render it, and this cli does not render an install module on core 2.
- Hidden: the pin tool `hack/controller-pin` and the instance that install makes.

### Cascade task and pin report

- Commands: `task -x deps:cascade`. It reads `CASCADE_RESOLVER` (the absolute path of the resolver), `CASCADE_ALLOW_DIRTY` (`1` lets a run start on a tree with changes) and `CASCADE_BASE` (the base of the version advance, default `origin/main`).
- Exit codes: 0, the working tree changed; 3, nothing to do. Any other exit code is an error, as before.
- A caller must know: the core key is `opmodel.dev/core@v1`. A module file with no dependency under that key stops the task with the name of the file and the key.
- Pin report: `.tasks/cascade/pins.sh WORKTREE` or `.tasks/cascade/pins.sh <ref>` prints one row for each pin: key, display name, class, version, labels. The core row is `opmodel.dev/core@v1`, `core`, `shipped`, read from `templates/minimal/cue.mod/module.cue`.
- Suite: `task -x deps:cascade:test`; `CASCADE_TEST_SET=offline` runs the set with no network. `task cascade:wiring:check` checks the references to the org workflow repo offline.
- Hidden: the shell functions of `cascade.sh`.

## Libraries

Settled at Program design.

- Go module `github.com/open-platform-model/library`, version `v1.0.0-beta.11` (was `v1.0.0-beta.10`), known. Not checked: it is OPM's own module.
- CUE module `opmodel.dev/core`, version `v1.2.0` (was `v2.0.0-beta.4`), known. Not checked: it is OPM's own module, from OPM's own registry.
- CUE module `opmodel.dev/catalogs/opm`, version `v4.9.0` (was `v4.8.0`), known. Not checked: it is OPM's own module, from OPM's own registry.
- CUE module `opmodel.dev/modules/opm_controller`, the first version that is built on core 1, which the session that starts the build names (was `0.1.2`), known. Not checked: it is OPM's own module, from OPM's own registry.

## Docs

Settled at Slices and tests.

### New

- A reader must learn that the two skew tests of the e2e suite skip while no catalog build older than the examples' exists on core 1, and that they run again by themselves: `references/fixtures.md`.

### Changed

- The schema that the glossary names, in `GLOSSARY.md`: it is `opmodel.dev/core@v1`. Search for `opmodel.dev/core@v2`.
- The example imports in `docs/design/cue-in-go.md` and `docs/comparisons/opm-vs-kubevela.md`. Search for `opmodel.dev/core@v2`.
- The core line in the comments and skip messages of the tests and of the test modules. Search for `core@v2` and `core v2`.
- How the commit of the org workflow repo moves, in `references/cascade-wiring.md`: also in the pull request that changes a recorded cascade file. Search for `pin the cascade`.

### Retired

- `opmodel.dev/core@v2` as the core of the templates, the fixtures and the examples. The sentence on the beta line in `CONSTITUTION.md`, `openspec/config.yaml` and `references/release-line.md` keeps it: that note retires as a whole at 1.0.0. The RFC under `docs/rfc/`, the changelog and the archived changes keep it as history.
- Catalog `v4.0.0` as the older build of the skew tests.
- The core 2 prereleases (`v2.0.0-alpha.*`) as the older cores of the tests.

### Removed

none

## Slices

### S1: The cli builds on core 1

Delivers: Core already ahead of the catalog's pin stays; A hold on core holds the catalog; Catalog and core are reported; The pin report names core at major 1; The task finds nothing to move after the crossing; No hold is left; A platform on core 1.1.0 is refused with the re-pin command; An older-core --platform directory is refused with the re-pin command; The record shows the renders of the built branch; No retired-schema imports outside legacy; Vet fixtures exercise current schema; No tracked module file pins core 2; Every old core or catalog pin in a test module is accounted for; Bumped test trees still pass; A deliberately old pin carries its reason; A golden may be listed with a reason; A skew test skips while no older build exists; UUID is deterministic; Labels are populated from CUE evaluation; The core schema is on the major that library names; Catalog pins come from the module; A catalog's own dependencies are closed over; No local default platform is needed; The flag overrides the deps; Deploying commands keep the platform; A local catalog checkout is rendered; A published module renders against its own deps; A module without a catalog dependency renders against an empty registry; Core never falls below the kernel's verified release; A provider-fulfilled demand names the platform flag; Unchanged deps reuse the cache; Package for a published module; Builds with no step in between; Missing dependency is added; Unused dependency is removed; Newer major on an incompatible core is skipped; Major without a core dependency is skipped; Nothing compatible; Report names the selection; Each template pins core 1.2.0 and catalog 4.9.0; A template passes the publish gates on core 1
Seam: Kernel on core 1; Templates and fixtures on core 1; Cascade task and pin report; Record of the move; Docs
May affect: internal/cmd/module/eval_test.go; internal/cmd/module/vet_test.go; internal/cmd/platform/check_test.go; internal/cmdutil/registry_test.go; internal/config/kernel_test.go; internal/config/platform_hint_forms_test.go; internal/config/platform_test.go; internal/cueedit/tree_test.go; internal/instinit/render_test.go; internal/instinit/write_test.go; internal/platform/generate_test.go; internal/platform/moduledeps_test.go; internal/platform/resolve_test.go; internal/workflow/render/advisories_test.go; internal/workflow/render/instance_deps_test.go; internal/workflow/render/unset_values_test.go; internal/modref/modref_test.go; internal/modref/resolve_test.go; tests/e2e/instance_build_test.go; tests/e2e/instance_init_test.go; tests/e2e/mod_build_published_test.go; tests/e2e/mod_tidy_test.go; .tasks/cascade/test.sh
Depends on: none
Done when: `task fmt:check`, `task vet` and `task lint` pass, `task test:unit` and the e2e suite pass against the seeded local registry with no cluster reachable, `task test:fixtures` passes with the mapping of that registry, `CASCADE_TEST_SET=offline task -x deps:cascade:test` passes, the two changed cascade scripts have the sha256 of this design, no tracked `cue.mod/module.cue` names `opmodel.dev/core@v2`, and the record holds the renders of the built branch.
Evidence: `evidence/01-cli-on-core-v1/README.md` (what fails with the kernel on core 1, the crossing with the `cue` module commands, the cascade task after the crossing, the tests that need something older, the renders before and after, the publish gates as a dry run, the walk of a published module); `evidence/01-cli-on-core-v1/cascade/cascade-files.patch` (the planned bytes of the cascade files); `evidence/01-cli-on-core-v1/cascade/cascade-frozen.planned` (the planned frozen-pins file)

### S2: The controller pin on core 1

Delivers: The release pin check renders the pinned module; The cluster check installs the pinned module
Seam: Controller pin
May affect: internal/controller/crds/crds_test.go; internal/controller/install_test.go; tests/e2e/controller_test.go
Depends on: S1
Done when: `internal/controller/pin.go` names the install module version and the controller version that the session that starts the build named, `task deps:release-check` passes, and `task test:unit` passes.
Evidence: `evidence/01-cli-on-core-v1/README.md` (a cli on core 1 does not render install module 0.1.2, and the release pin check fails on it)

### S3: The pin of the org workflows

Delivers: A .github change arrives as one pin pull request; The pinned commit records the tree's cascade files
Seam: Cascade task and pin report
May affect: .tasks/cascade/test.sh
Depends on: S1, S2
Done when: all six references to the org workflow repo name the commit that the session that starts the build named, `task cascade:wiring:check` passes, and the full set of `task -x deps:cascade:test` passes with the new case against the seeded local registry.
Evidence: `evidence/01-cli-on-core-v1/README.md` (the checksums of the planned cascade files, the pinned commit of the org workflow repo and what its receiver refuses)
