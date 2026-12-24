# Capability: config-commands

## Purpose

The `opm config` command group: `init` writes the scalar config file `~/.opm/config.cue` offline and seeds no platform, and `vet` proves the configuration loads and warns about a leftover platform directory from an earlier release.

## Requirements

### Requirement: Config vet respects path overrides

The `opm config vet` command SHALL respect `--config` flag and `OPM_CONFIG` environment variable for config path resolution.

#### Scenario: Validate custom config path via flag

- **WHEN** `opm config vet --config /custom/config.cue` is run
- **THEN** validation uses `/custom/config.cue` instead of default

#### Scenario: Validate custom config path via environment

- **WHEN** `OPM_CONFIG=/custom/config.cue` is set
- **WHEN** `opm config vet` is run
- **THEN** validation uses `/custom/config.cue` instead of default

### Requirement: `opm config init` creates the default configuration `config.cue` in `~/.opm/`

The `opm config init` command SHALL create the default configuration in `~/.opm/`.
The command creates:

- `~/.opm/config.cue`: scalar-only configuration file (registry, kubernetes, log) with no CUE imports

#### Scenario: Initialize configuration for first time

- **WHEN** `opm config init` is run
- **WHEN** no configuration exists at `~/.opm/config.cue`
- **THEN** `~/.opm/` directory is created with 0700 permissions
- **THEN** `~/.opm/config.cue` is written with 0600 permissions
- **THEN** no `~/.opm/platform/` directory and no `~/.opm/platform.cue` file is written
- **THEN** success message lists created files
- **THEN** message suggests: "Validate with: opm config vet"

#### Scenario: Refuse to overwrite existing configuration

- **WHEN** `opm config init` is run
- **WHEN** `~/.opm/config.cue` already exists
- **THEN** command fails with validation error
- **THEN** error message: "configuration already exists"
- **THEN** hint: "Use --force to overwrite existing configuration."

#### Scenario: Force overwrite existing configuration

- **WHEN** `opm config init --force` is run
- **WHEN** `~/.opm/config.cue` already exists
- **THEN** existing files are overwritten
- **THEN** success message lists created files

### Requirement: `opm config init` writes no platform module or platform file

The `opm config init` command SHALL NOT write a platform module or any platform file: no `~/.opm/platform/` directory and no data-only `~/.opm/platform.cue`.
An existing `~/.opm/platform/` directory SHALL be left untouched, with `--force` or without.
When a legacy data-only `~/.opm/platform.cue` exists, `--force` SHALL remove it with a printed note.

#### Scenario: An existing platform directory is left alone

- **WHEN** `opm config init --force` is run and `~/.opm/platform/` exists from an earlier release
- **THEN** the directory and its contents SHALL be unchanged afterwards

#### Scenario: Legacy data-only platform file is removed

- **WHEN** `opm config init --force` is run and a legacy data-only `~/.opm/platform.cue` exists
- **THEN** the legacy file is removed, and the output notes the removal

### Requirement: `opm config init` remains offline

The `opm config init` command SHALL remain normatively offline: it SHALL NOT run `cue mod tidy` or any registry operation.

#### Scenario: Init stays offline

- **WHEN** `opm config init` is run
- **THEN** it SHALL NOT run `cue mod tidy` or any registry operation

### Requirement: `opm config vet` validates the `~/.opm` configuration with two checks

The `opm config vet` command SHALL validate the `~/.opm` configuration.
Checks performed:

1. Config file exists at resolved path
2. Config file is syntactically valid CUE and satisfies the embedded config schema (no imports, no removed fields)

#### Scenario: Missing config file fails with actionable error

- **WHEN** `opm config vet` is run
- **WHEN** `~/.opm/config.cue` does not exist
- **THEN** command fails with not-found error
- **THEN** hint: "Run 'opm config init' to create default configuration"

#### Scenario: Stale providers block fails with migration hint

- **WHEN** `opm config vet` is run against an old config.cue containing `providers:` or a `~/.opm/cue.mod/`
- **THEN** validation SHALL fail naming the removed field
- **AND** the hint SHALL say to re-run `opm config init` (or remove the field and `cue.mod/`)

### Requirement: `opm config vet` builds no platform module and warns about a `platform/` directory

The `opm config vet` command SHALL NOT build, load or require any platform module.
When a `platform/` directory exists beside the config file, vet SHALL pass and SHALL print a warning that the directory is no longer read by any command, can be passed with `--platform <dir>`, and is safe to delete.

#### Scenario: A leftover platform directory warns

- **WHEN** `opm config vet` is run
- **WHEN** config.cue is valid and `~/.opm/platform/` exists
- **THEN** command succeeds
- **THEN** a warning SHALL say the directory is no longer read, can be passed with `--platform`, and is safe to delete
- **THEN** the directory SHALL NOT be built or loaded

### Requirement: `opm config vet` fails on a leftover legacy `~/.opm/platform.cue`

A leftover legacy data-only `~/.opm/platform.cue` SHALL fail vet naming the file, with the hint to re-run `opm config init --force`.

#### Scenario: Legacy platform file fails with migration hint

- **WHEN** `opm config vet` is run and a data-only `~/.opm/platform.cue` exists
- **THEN** validation SHALL fail naming the legacy file
- **AND** the hint SHALL say to re-run `opm config init --force`

### Requirement: `opm config vet` prints a styled line for each passing check

Each check SHALL print a styled line to stdout using `FormatVetCheck` as it passes; on failure, previously-passing checks SHALL remain visible.
(Requirement: `opm config vet` validates the `~/.opm` configuration with two checks)

#### Scenario: Valid configuration passes validation

- **WHEN** `opm config vet` is run
- **WHEN** config.cue is valid
- **THEN** command succeeds
- **THEN** output SHALL contain a checkmark line for each passing check and no platform check

### Requirement: `opm config init` writes the config file that was named

`opm config init` SHALL write the file of `--config`, else of `OPM_CONFIG`, else `~/.opm/config.cue`, creating its directory, and SHALL leave every other file untouched. A leading `~` SHALL name the home directory. The rules of the default file for an existing file and `--force` SHALL apply to the named file.

#### Scenario: A named file is written

- **WHEN** `opm config init --config <file> --force` is run
- **THEN** `<file>` is written
- **AND** `~/.opm/config.cue` is unchanged

### Requirement: The legacy platform file rules apply to the default config path only

The legacy `platform.cue` rules of `opm config init` and `opm config vet` SHALL apply beside the default config file only: a `platform.cue` beside another config file is the user's own.

#### Scenario: A platform file beside a named config file is kept

- **WHEN** `opm config init --config <dir>/config.cue` runs and `<dir>/platform.cue` exists
- **THEN** `platform.cue` is kept, and `opm config vet --config <dir>/config.cue` passes

### Requirement: A config hint names the file that was named

A command that a hint of a config error names SHALL carry the `--config` that the user gave.

#### Scenario: A hint names the same file

- **WHEN** `opm config vet --config <file>` finds no file
- **THEN** the hint is `opm config init --config <file>`
