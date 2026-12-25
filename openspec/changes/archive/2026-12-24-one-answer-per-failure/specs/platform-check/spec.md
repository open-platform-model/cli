## MODIFIED Requirements

### Requirement: The checked platform is resolved like every other command's

`opm platform check` SHALL resolve which platform to check using the CLI's existing precedence and SHALL report the resolved location and how it was chosen, so a report can never be misread as describing a different platform. It MAY accept a platform directory as a positional argument, which takes precedence over the flag and the configured default.

#### Scenario: The report states its provenance

- **WHEN** the command runs with no argument and no flag, against the configured default platform
- **THEN** the report's first line names the resolved directory and that it came from the configured default

#### Scenario: A directory argument wins

- **WHEN** the command is given a platform directory argument while a different platform is configured
- **THEN** the argument's directory is checked and the report names it

#### Scenario: A directory that is not a platform module is refused

- **WHEN** the resolved location is a directory with no CUE module manifest
- **THEN** the command exits 2 naming the directory, before any build is attempted, and a directory that does not exist exits 5
