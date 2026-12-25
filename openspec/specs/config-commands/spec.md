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

### Requirement: `opm config vet` prints a styled line for each passing check

Each check SHALL print a styled line to stdout using `FormatVetCheck` as it passes; on failure, previously-passing checks SHALL remain visible.
(Requirement: `opm config vet` validates the `~/.opm` configuration with two checks)

#### Scenario: Valid configuration passes validation

- **WHEN** `opm config vet` is run
- **WHEN** config.cue is valid
- **THEN** command succeeds
- **THEN** output SHALL contain a checkmark line for each passing check and no platform check

### Requirement: `opm config init` writes the config file that was named

`opm config init` SHALL write the file of `--config`, else of `OPM_CONFIG`, else `~/.opm/config.cue`, creating its directory, and SHALL change no other file but a saved copy. A leading `~` SHALL name the home directory. An existing named file SHALL need `--force`, and SHALL also be an opm config.

#### Scenario: A named file is written

- **WHEN** `opm config init --config <file> --force` is run
- **THEN** `<file>` is written
- **AND** `~/.opm/config.cue` is unchanged

### Requirement: The legacy platform file rules apply to the default config path only

The legacy `platform.cue` notices of `opm config init` and `opm config vet` SHALL apply beside the default config file only: a `platform.cue` beside another config file is the user's own.

#### Scenario: A platform file beside a named config file is kept

- **WHEN** `opm config init --config <dir>/config.cue` runs and `<dir>/platform.cue` exists
- **THEN** `platform.cue` is kept, and `opm config vet --config <dir>/config.cue` passes

### Requirement: A config hint names the file that was named

A command that a hint of a config error names SHALL carry the `--config` that the user gave.

#### Scenario: A hint names the same file

- **WHEN** `opm config vet --config <file>` finds no file
- **THEN** the hint is `opm config init --config <file>`

### Requirement: `opm config init` writes no platform and deletes no file

`opm config init` SHALL NOT write a platform module or platform file and SHALL NOT delete any file. It SHALL leave a `~/.opm/platform/` directory and a data-only `~/.opm/platform.cue` as they are. For the latter it SHALL print one notice that no command reads the file and that the user can delete it.

#### Scenario: An existing platform directory is left alone

- **WHEN** `opm config init --force` is run and `~/.opm/platform/` exists from an earlier release
- **THEN** the directory and its contents SHALL be unchanged afterwards

#### Scenario: A legacy platform file is left alone

- **WHEN** `opm config init --force` is run and a data-only `~/.opm/platform.cue` exists
- **THEN** the file SHALL remain, and the output SHALL name it in a notice

### Requirement: `opm config vet` names a leftover legacy platform file and passes

A data-only `~/.opm/platform.cue` SHALL NOT fail `opm config vet`. The command SHALL print one notice that no command reads the file and that the user can delete it.

#### Scenario: A legacy platform file is a notice

- **WHEN** `opm config vet` is run with a valid config and a data-only `~/.opm/platform.cue`
- **THEN** it SHALL exit 0 and name the file

### Requirement: `--force` replaces a named file only when it is an opm config

A file named by `--config` or `OPM_CONFIG`, other than the default path, SHALL be replaced only when it has the package clause `config` or starts with `// OPM CLI Configuration`. Else `init` SHALL name the file, change nothing and exit 2. At the default path any regular file may be replaced.

#### Scenario: A file of something else is named

- **WHEN** `opm config init --config <file> --force` names a file of another package
- **THEN** it SHALL exit 2 and `<file>` SHALL be unchanged

#### Scenario: A broken default config

- **WHEN** `opm config init --force` is run and the default config file does not parse
- **THEN** it SHALL be replaced

### Requirement: `--force` saves the old config before it replaces it

Before `init` replaces a config file with other content, it SHALL save the old content with mode 0600 to the first free name of `<file>.bak`, `<file>.bak.1`, `<file>.bak.2` and print that path. It SHALL NOT replace an earlier copy. When the content is equal, it SHALL save none.

#### Scenario: A copy exists already

- **WHEN** `<file>.bak` exists and `--force` replaces `<file>`
- **THEN** the old content SHALL be in `<file>.bak.1` and `<file>.bak` SHALL be unchanged

### Requirement: `opm config init` writes a linked config behind the link

When the config path is a symbolic link, `init` SHALL write the file that the link points to and SHALL keep the link.

#### Scenario: A linked config

- **WHEN** `--force` runs on a config path that is a link to an opm config
- **THEN** the link SHALL remain and its target SHALL hold the new config
