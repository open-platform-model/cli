# Spec Delta

## ADDED Requirements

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
