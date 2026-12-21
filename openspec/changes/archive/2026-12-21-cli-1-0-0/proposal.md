# Proposal

## Why

The cli releases 1.0.0. Two parts of that switch make three spec texts false:

- The controller install module that the cli pins moves to 1.0.0, so its path is now `opmodel.dev/modules/opm_controller@v1`. The cascade pin report names the module at the major of the pinned version. The spec still names the key `opmodel.dev/modules/opm_controller@v0`.
- `release-please-config.json` sets `prerelease: false` on the package `.`. The spec still says that the package releases on a `beta` prerelease line, and two scenarios expect a next `-beta.N` version.

This change makes the specs true again. It ships in the pull request of the switch.

## What Changes

- `deps-cascade`: the pin report names the controller module row at the major of `PinnedModuleVersion` (`@v0` for a `0.y.z` pin, `@v1` for a `1.y.z` pin). A new scenario covers the two majors.
- `release-workflow`: the package releases on the stable line. A `fix` (and each other releasing type) raises the patch, a `feat` the minor, and a `!` in the title the major. No proposed version has a `-beta.N` suffix. The first release after the beta line is `1.0.0`.
- `release-workflow`: the requirement on the release-please job is removed and added again with a new name, and a new requirement holds the version rule of the stable line. The old scenario "Releases without a release-as key stay on the beta line" cannot keep a true name on the stable line, and a MODIFIED delta cannot drop or rename a scenario.
- `release-workflow`: the scenario "Breaking change marked in the title" keeps its name. It now expects the next major.

The code and docs of the switch are in the same pull request: the module pin and the cascade scripts, and the release setting with its docs.

## User stories

- As a user of the cli, I want stable release versions with no `-beta.N` suffix, so that a version number tells me if an upgrade can break my work.
- As a maintainer of this repo, I want the pin report to name the controller module at its real major, so that a cascade pull request names the module that it moves.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `deps-cascade`: the controller module row of the pin report names the major of the pin.
- `release-workflow`: the release-please job drives a stable version line; a breaking change raises the major.

## Impact

**SemVer:** the pull request title is `feat: release the cli 1.0.0`. With `prerelease: false`, release-please proposes `1.0.0` from `1.0.0-beta.19` for any releasable type. After it, normal SemVer applies: PATCH for a fix, MINOR for a feature, MAJOR for a break.

**Commands and packages:** no command, flag or exit code changes. `opm controller install` gets new help text for its `--version` flag and its example. The changed files are `release-please-config.json`, the scripts in `.tasks/cascade/`, `internal/controller/pin.go` with the embedded CRD manifests, `internal/cmd/controller/install.go`, and the docs of the release line.

**Complexity (Principle VII):** none added.

## Enhancement

None.
