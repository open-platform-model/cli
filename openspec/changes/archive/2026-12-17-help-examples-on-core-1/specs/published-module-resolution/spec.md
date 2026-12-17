## MODIFIED Requirements

### Requirement: `--version` accepts exactly the forms `vN` and `X.Y.Z` or `X.Y.Z-<prerelease>` and any other value is refused with exit code 2

`--version` SHALL accept exactly two forms: `vN` (for example `v1`) selects the newest release within major N, and a bare SemVer `X.Y.Z` or `X.Y.Z-<prerelease>` (for example `1.1.0`) pins that exact published tag. Any other value, including `v1.1.0`, SHALL be refused with exit code 2 before any registry access, and the message shows both accepted forms.

**Source**: enhancement 0016 ("`opm instance init` mirrors `opm module init`, takes a major-free module path, and floats to the highest core-compatible major when no version is given").

#### Scenario: Malformed selector

- **WHEN** the selector is `v1.1.0`
- **THEN** the command exits 2 without contacting the registry and shows the forms `v1` and `1.1.0`

## ADDED Requirements

### Requirement: The help shows a pinned release that is built on the core major of this CLI

Each example of a pinned release in the help of `opm module build`, `opm module apply` and `opm instance init` SHALL name `1.1.0`, a release of `opmodel.dev/modules/web_app` that is built on `opmodel.dev/core@v1`, the core major of this CLI. The help of these commands SHALL NOT name `1.0.4`, a release that is built on core major 2 and that this CLI refuses.

#### Scenario: module build shows a pinned release on core 1

- **WHEN** the help of `opm module build` is read
- **THEN** its text on `--version` says `--version 1.1.0 pins that release`, its example of a pinned release is `opm module build opmodel.dev/modules/web_app --version 1.1.0 -f values.cue`, and the help does not hold `1.0.4`

#### Scenario: module apply shows a pinned release on core 1

- **WHEN** the help of `opm module apply` is read
- **THEN** its text on `--version` says `1.1.0: that release`, and the help does not hold `1.0.4`

#### Scenario: instance init shows a pinned release on core 1

- **WHEN** the help of `opm instance init` is read
- **THEN** its example of a pinned release is `opm instance init web opmodel.dev/modules/web_app --version 1.1.0 -n demo --dir deploy/web`, and the help does not hold `1.0.4`
