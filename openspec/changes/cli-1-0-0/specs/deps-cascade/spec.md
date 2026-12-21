## MODIFIED Requirements

### Requirement: The pins script reports the library and controller pins

`.tasks/cascade/pins.sh <ref>` SHALL report five pins, each `v`-prefixed: `github.com/open-platform-model/library` from `go.mod`; `github.com/open-platform-model/opm-controller` from `PinnedControllerVersion` in `internal/controller/pin.go`; `opmodel.dev/modules/opm_controller` at the major of `PinnedModuleVersion` in the same file, so a module release for the same controller still shows as a moved pin. Source: workspace RELEASING.md, section "The cascade", "Title from diff class".

#### Scenario: A module-only pin move is reported

- **WHEN** a run moved only the controller module pin, in its major, to a module version that deploys the same controller version, and the pin is `1.0.0` before the move
- **THEN** `task -x deps:cascade:title` prints a `fix(deps)` title counting one moved pin, and `task -x deps:cascade:body` prints one table row for `opmodel.dev/modules/opm_controller@v1` and none for `github.com/open-platform-model/opm-controller`

#### Scenario: The module row names the major of the pin

- **WHEN** `.tasks/cascade/pins.sh WORKTREE` runs on a tree whose `PinnedModuleVersion` is `0.2.3`, and again on a tree whose `PinnedModuleVersion` is `1.0.0`
- **THEN** the first run prints the module row with the key `opmodel.dev/modules/opm_controller@v0` and the version `v0.2.3`, the second prints it with the key `opmodel.dev/modules/opm_controller@v1` and the version `v1.0.0`, and neither run prints a module row at the other major
