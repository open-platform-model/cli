# Proposal

## Why

The tools release 1.0.0 on core 1.2.0, because a stable release cannot build on a beta. The cli still renders with a kernel on `opmodel.dev/core@v2.0.0-beta.4`, and it holds its catalog pin at 4.8.0, the last catalog on core 2. Catalog 4.9.0, the first catalog on core 1, is released, and library has released its kernel on core 1. A kernel on one core major does not render with a catalog on the other, so the cli takes the library release on core 1, catalog 4.9.0, the end of its hold and a controller module on core 1 in one change. It is the last repo move of this stage of the road to 1.0.0 (tracker: open-platform-model/.github issue 38).

## What Changes

- **BREAKING**: the cli builds on the library release whose kernel is on core 1.2.0. Every render, every generated platform and every instance is on core major 1. This reaches each render-bearing command: `opm module build`, `vet` and `apply`, `opm instance build`, `vet`, `apply` and `init`, and `opm platform check`.
- **BREAKING**: the three templates import `opmodel.dev/core@v1` and pin core `v1.2.0` and catalog `v4.9.0`, each with a new version. A module that `opm module init` writes is on core 1.
- **BREAKING**: the default controller module is the first one that is built on core 1, with the controller release that it deploys. `opm controller install` installs a controller on core 1.
- Every fixture, example and test module moves to core 1 and catalog 4.9.0: 14 module files in all. The `cue` module commands, the fixture script and the repo's own cascade task move every pin; none is edited by hand.
- The cascade task and its pin report read core under the key `opmodel.dev/core@v1`. The hold of the catalog pin at 4.8.0 (`.cascade-hold`) ends.
- The tests that need a core older than the kernel reads use core 1.1.0. Two tests of `opm platform check` go, with their requirement text: they need a core that holds the contract inventory without a later report, and core major 1 has no such release.
- The two e2e tests of version skew name catalog 4.9.0 as the older build and skip with that reason while the examples pin 4.9.0. They run again when the examples pin a later catalog.
- The last slice pins the commit of the org workflow repo that records the new cascade files.

## User stories

- As a module author, I want `opm module init` to write a module on core 1, so that it renders with the catalog that a fresh install writes.
- As a cluster operator, I want `opm controller install` to install a controller on core 1, so that the controller and the catalog in my Platform are on one core major.
- As a user of the cli, I want one note that says what I must change before I upgrade, so that I upgrade in one step.
- As a maintainer of the catalog, I want a released cli on core 1, so that the catalog can pin it as its release tool.
- As a maintainer of this repo, I want the cascade task on the new core key, so that the bot moves the pins again after the hold ends.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `kernel-render`: the older-core refusal names core `v1.1.0` and release `1.2.0`; the render on core 1 was compared with the render before the move (added).
- `instance-building`: the builder loads the core that library names, `opmodel.dev/core@v1`; the requirement that named core major 2 goes.
- `platform-check`: one requirement on the older-core refusal takes the place of two, with a scenario on core `1.1.0`.
- `platform-resolution`, `instance-init`, `dependency-tidy`, `published-module-resolution`: the examples of their scenarios name core major 1.
- `instance-inventory`: the requirement on the module identity names core metadata, with no core major in its title or text.
- `template-modules`: the templates are built on the core major of the kernel (added).
- `controller-lifecycle`: the pinned controller module is built on the core major of the kernel (added).
- `test-fixture-lineage`: the current schema line is `opmodel.dev/core@v1`; the frozen entries name the new core key; a test that waits for an older catalog build skips with its reason (added).
- `deps-cascade`: the core key is `opmodel.dev/core@v1` in the task and in the pin report; a move across a core major is made with the `cue` module commands (added).
- `release-cascade-wiring`: the commit of the org workflow repo may move in the pull request that changes a recorded cascade file, and the full cascade suite compares the recorded checksums with the tree.

## Impact

**SemVer: MAJOR after GA; on the beta line it ships as the next beta, 1.0.0-beta.15.** The title is `feat!: build the cli on core 1.2.0`.

**Commands and packages:** no command, no flag and no exit code changes. One Go value outside the tests changes: the constant `DefaultCorePath` in `internal/config`. Three error messages outside the tests change as well: the refusal of a core schema that lacks `#IdentityPackage` in `opm module vet` and `opm module publish`, and the refusal of one that lacks `#CatalogMemberFQNGate` or `#TraitOptionalGate` in `opm catalog publish`. They named core 2. They now name `opmodel.dev/core` `v1.2.0` or later and tell the user to check that the registry serves it. A comment in `internal/workflow/render/moduleref.go` also changed from core 2 to core 1. This is a decision of the owner, made at verify on 2026-12-14. The core major of the kernel and of the walk of a published module comes from library. `internal/controller/pin.go` and the embedded CRD manifests change through `task controller:pin`.

**What a consumer must change (the note of the pull request body):**

1. Give each module core major 1 in its dependency list, through its own imports (`opmodel.dev/core@v1` at `v1.2.0` or later) or through a catalog on core 1 (`opmodel.dev/catalogs/opm` at `v4.9.0` or later). Without it a render fails with `import failed` at the instance that the cli makes, or with `cannot find module providing package opmodel.dev/core@v1`.
2. Move each platform directory, and the cluster Platform, to core 1 and to a catalog that is built on core 1: `opmodel.dev/catalogs/opm` at 4.9.0 or later. A platform on core 1 with an older catalog fails in the render with `output is not concrete`, or does not build. A platform module on core 1.1.0 is refused with the command that re-pins it. A platform directory that is wholly on core 2 still renders today; this is not kept, because library plans a plain refusal for it.
3. A published module renders with this cli only from a release that holds core major 1, at `v1.2.0` or later, in its dependency list. Until a module has such a release, no version of it renders. With no version named, the cli passes each major whose release names core 2 alone and takes the newest major that names core 1, which can be a release of the old generation: the error then names an identity mismatch, not the cause.
4. `opm controller install` installs the controller that is built on core 1. Move the cluster Platform to catalog 4.9.0 or later with it.
5. A registry mirror must hold `opmodel.dev/core` at `v1.2.0`.

**Other repos, in order:**

1. The controller moves to core 1 and releases. Its install module then releases on core 1, with that controller.
2. The partner change in the org workflow repo merges (its content is in `design.md`).
3. This change merges, with the pin of that install module and of that commit. The cli releases.
4. The catalog pins that cli as its release tool.
5. Library releases one more beta, as the road to 1.0.0 has it.

Points 4 and 5 are later pull requests and are not planned here.

**What waits:** the second slice needs the install module on core 1 in the registry and a docs bundle of its controller release. The third slice needs the merge commit of the partner change. The first slice needs nothing that is not published today. The pull request is ready to merge only after the third slice: before it, the required check `E2E (kind, embedded operator)` cannot install the pinned controller module.

**A check that is not required stays red until the merge:** `Cascade task (network)` runs three scenarios that resolve the tree's podinfo fixture from GHCR, which holds a new fixture version only after the merge.

**Open pull requests:** the bot's pull request that bumps library alone is replaced by this change. The release pull request stays as it is; the release bot rebuilds it after the merge.

**Complexity (Principle VII):** none added. The cascade files change one key each. No new code path.

## Enhancement

None.
