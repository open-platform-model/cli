## ADDED Requirements

### Requirement: A named config file must exist

When the config file is named by `--config` or `OPM_CONFIG` and does not exist, a command that loads the config SHALL fail with exit code 5. Only the default file MAY be absent. `opm config init` SHALL still create a named file.

#### Scenario: A misspelt path

- **WHEN** `--config` names a file that does not exist
- **THEN** the command exits 5 and contacts no cluster
