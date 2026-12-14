## MODIFIED Requirements

### Requirement: Maintained fixtures and examples import only the current published schema line
Fixtures and examples consumed by tests or presented as current documentation SHALL import only the current published schema line (`opmodel.dev/core@v1` and the versioned `opmodel.dev/catalogs/opm@v4` packages). Artifacts kept for a retired line SHALL live under an explicitly marked legacy location with a note naming the line they document, and SHALL NOT be consumed by any test.

#### Scenario: No retired-schema imports outside legacy

- **WHEN** the repo is grepped for retired-line imports (`opmodel.dev/core@v2`, `core/v1alpha1`, `modulerelease@v1`, `opm/v1alpha1`) outside the marked legacy location
- **THEN** there SHALL be no matches in fixtures, examples, or test inputs

#### Scenario: Vet fixtures exercise current schema

- **WHEN** the module vet tests run
- **THEN** their fixtures SHALL be `core@v1`-line modules exercising the same behaviors (valid module, debug values) as before the port

#### Scenario: No tracked module file pins core 2

- **WHEN** the tracked `cue.mod/module.cue` files outside `openspec/changes/archive/` are searched for `opmodel.dev/core@v2`
- **THEN** none is found

### Requirement: A test pin is moved to the release cascade's target unless `.cascade-frozen` lists it with a reason
Each `opmodel.dev/core@v1` or `opmodel.dev/catalogs/*` pin in a test input that tests resolve from a registry SHALL be moved to the release cascade's target, unless `.cascade-frozen` lists it with a reason.
- **Test inputs** include a test module's `cue.mod/module.cue` and a module file a test writes from a Go literal. (Requirement: A core pin already newer than the cascade target stays) (Requirement: A pin that is old only because a tree was copied or an upstream release moved on is not frozen)

#### Scenario: Every old core or catalog pin in a test module is accounted for

- **WHEN** the tracked `cue.mod/module.cue` files under `tests/` and `internal/` are read, and their `opmodel.dev/core@v1` and `opmodel.dev/catalogs/*` pins are compared with the cascade target (the newest published catalog, and the core that catalog pins)
- **THEN** each one that is older than its target is at or under a path listed in `.cascade-frozen`, with that module path among its pins

#### Scenario: Bumped test trees still pass

- **WHEN** the module vet, module eval, render, instance-init, skip-unprovided and duplicate-identity tests run against the bumped trees, with the canonical registry mapping, which maps both `testing.opmodel.dev` and `opmodel.dev` to `ghcr.io/open-platform-model`
- **THEN** they pass without skipping for an unresolvable core

### Requirement: A `.cascade-frozen` entry names the file or directory, the frozen module paths and a one-sentence reason
- **`.cascade-frozen` entries.** Each entry SHALL name the repo-relative file or directory, the module paths frozen there, and a one-sentence reason saying why the pin must stay old. The file uses the format in workspace RELEASING.md, section "Cascade files".
A literal that a test only compares as expected output and never resolves from a registry (a golden) MAY also be listed, with a reason saying so, so that it is not mistaken for a stale pin.

#### Scenario: A deliberately old pin carries its reason

- **WHEN** `.cascade-frozen` is read
- **THEN** every entry has a non-empty `path` that exists in the repo, a non-empty `pins` list, and a non-empty `reason`
- **AND** it lists `tests/e2e/instance_build_test.go` with `opmodel.dev/core@v1` and `opmodel.dev/catalogs/opm@v4`, whose tests need an older core to be refused and name the catalog build that the skew tests wait to be older
- **AND** it lists `internal/cmd/platform/check_test.go` with `opmodel.dev/core@v1`, whose test needs an older core to be refused
- **AND** it lists `internal/instinit/render_test.go` with `opmodel.dev/core@v1`, whose golden asserts rendered text that carries the old core version

#### Scenario: A golden may be listed with a reason

- **WHEN** a literal that a test only compares as expected output and never resolves from a registry (a golden) is listed in `.cascade-frozen`
- **THEN** its reason says so, so that it is not mistaken for a stale pin

## ADDED Requirements

### Requirement: A test that waits for an older published catalog build skips with its reason

A registry-backed test that needs a published catalog build older than the build that the examples module pins SHALL skip with that reason while the build that it names is not older than the examples' build. The test SHALL run when the examples pin a later build.

#### Scenario: A skew test skips while no older build exists

- **WHEN** `examples` pins catalog `v4.9.0` and the two skew tests of the e2e suite name `v4.9.0` as the older build
- **THEN** each test skips, and its message says that no catalog build older than `v4.9.0` exists on core 1 to skew against
