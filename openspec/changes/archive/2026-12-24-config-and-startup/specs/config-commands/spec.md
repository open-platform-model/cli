# Spec Delta

## ADDED Requirements

### Requirement: `opm config init` writes the config file that was named

`opm config init` SHALL write the file of `--config`, else of `OPM_CONFIG`, else `~/.opm/config.cue`, creating its directory, and SHALL leave every other config file untouched. The rules of the default file for an existing file, `--force` and a legacy platform file SHALL apply to the named file and its directory.

#### Scenario: A named file is written

- **WHEN** `opm config init --config <file> --force` is run
- **THEN** `<file>` is written
- **AND** `~/.opm/config.cue` is unchanged
