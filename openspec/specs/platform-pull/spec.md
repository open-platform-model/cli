# Capability: platform-pull

## Purpose

`opm platform pull`: reproducing a cluster's platform package on the laptop from the Platform CR's effective inputs, so a local build renders what the cluster renders (enhancement 0015, "A cluster's render is reproduced by pulling the operator-generated platform package").

## Requirements

### Requirement: pull reports what it reproduced

The command SHALL print the CR name and generation, the recorded package identity and the controller version from status (or that none is recorded), whether the effective registry or the spec was used, and every registry entry with its catalog, version, enabled flag and source. It SHALL print the stale-status and not-Ready warnings resolution raises. It SHALL end by naming the directory and the build command that consumes it.

#### Scenario: Provenance is printed

- **WHEN** the pull succeeds
- **THEN** the output names the generation, the package identity, the controller version, each entry's source, and the target directory

### Requirement: pull refuses to overwrite by accident

If `<dir>` exists and is not empty, the command SHALL refuse with the general error code unless `--force` is given. With `--force` it SHALL write `cue.mod/module.cue` and `platform.cue` and SHALL delete nothing. `--force` SHALL default to false.

#### Scenario: A non-empty target is refused

- **WHEN** `<dir>` holds files and `--force` is absent
- **THEN** the command fails naming the directory and the flag, and writes nothing

#### Scenario: Force on a folder with other files

- **WHEN** `<dir>` holds other files, neither of the two files, and `--force` is given
- **THEN** the command SHALL add the two files and every other file SHALL stay

### Requirement: pull has no local fallback

With no readable Platform CR the command SHALL fail with the not-found error code, naming the CR; no local platform stands in. A recorded registry that cannot be generated SHALL fail with the generation diagnostic: an unpublished pin as not found, a legacy spec without versions with the validation error code. A cluster that cannot be reached SHALL fail with the connectivity error code, and a read of the Platform that the cluster denies SHALL fail with the permission error code.

#### Scenario: No Platform CR

- **WHEN** the cluster has no Platform named `cluster`
- **THEN** the command exits with the not-found code and the message names the CR and says there is no cluster package to pull

### Requirement: `opm platform pull <dir>` is a cluster-facing command of the `platform` group

The CLI SHALL provide `opm platform pull <dir>`, registered under the `platform` group and cluster-facing (it accepts the kubeconfig and context flags the apply commands accept).

#### Scenario: The pull command accepts the cluster flags

- **WHEN** `opm platform pull <dir>` runs
- **THEN** the command SHALL be registered under the `platform` group and SHALL accept the kubeconfig and context flags the apply commands accept

### Requirement: `opm platform pull <dir>` writes the platform module that the cluster renders against to `<dir>`

`opm platform pull <dir>` SHALL read the cluster Platform through the same resolution the render commands use, generate the platform module from the effective registry (or the spec when none is recorded), and write the module's files to `<dir>`, so that `opm module build --platform <dir>` and `opm instance build --platform <dir>` render against the package the cluster renders against.

#### Scenario: A pulled package reproduces the cluster's render

- **WHEN** `opm platform pull ./cluster-platform` runs against a cluster whose Platform status records subscriptions and one registration-sourced catalog
- **THEN** `./cluster-platform` holds a platform module pinning every recorded catalog at its recorded version, and a local build against it resolves a provider contract exactly as the controller's render does

### Requirement: The module that `opm platform pull` writes is the generated module unchanged

The written module SHALL be the generated module unchanged: reserved module path, pinned closure, one importing entry per catalog.
(Requirement: `opm platform pull <dir>` writes the platform module that the cluster renders against to `<dir>`)

#### Scenario: The pulled module is the generated module

- **WHEN** the same CR is pulled twice
- **THEN** the two directories hold byte-identical files

### Requirement: `opm platform pull` writes nothing to the cluster and publishes nothing

`opm platform pull <dir>` SHALL NOT write to the cluster and SHALL NOT publish anything.

#### Scenario: The pull command writes nothing to the cluster

- **WHEN** `opm platform pull <dir>` runs
- **THEN** it SHALL NOT write to the cluster and SHALL NOT publish anything

### Requirement: pull replaces only the files of an earlier pull

An existing `platform.cue` SHALL be replaced only when its first line is the generated marker, and an existing `cue.mod/module.cue` only beside such a `platform.cue` and with a module path under `opmodel.dev/platforms/`. Else, or when `cue.mod` or a file is a link or of another type, the command SHALL name the path, say that nothing was changed, exit with the validation code and write nothing.

#### Scenario: An earlier pull is refreshed

- **WHEN** `<dir>` holds an earlier pull and `--force` is given
- **THEN** the two files SHALL be written again

#### Scenario: A file of the user is in the way

- **WHEN** `<dir>` holds a `platform.cue` without the marker and `--force` is given
- **THEN** the command SHALL exit 2 and `<dir>` SHALL be unchanged

#### Scenario: A link is in the way

- **WHEN** `platform.cue`, `cue.mod/module.cue` or `cue.mod` is a symbolic link
- **THEN** the command SHALL exit 2, and the link and its target SHALL be unchanged
