## MODIFIED Requirements

### Requirement: A usage error exits 1 and the root help documents the exit codes

A usage error SHALL exit with code 1 and print the error on standard error: an unknown command or flag, a flag value of the wrong type, flags that exclude each other, or a wrong argument count. `opm --help` SHALL print the exit code table of the cli and say that a command's own help states where it differs.

#### Scenario: Unknown flag

- **WHEN** `opm version --bogus` is run
- **THEN** the process SHALL exit 1 and standard error SHALL name the unknown flag

#### Scenario: Unknown command

- **WHEN** `opm nosuchcommand` is run
- **THEN** the process SHALL exit 1

#### Scenario: Missing argument

- **WHEN** `opm instance build` is run without its positional argument
- **THEN** the process SHALL exit 1 and nothing SHALL be rendered

#### Scenario: Root help carries the table

- **WHEN** `opm --help` is run
- **THEN** the output SHALL contain a section named `Exit codes` that lists the codes 0 to 5 with their meanings

#### Scenario: Exit code table

- **WHEN** `opm --help` is run
- **THEN** it lists 0 success; 1 general error, usage errors included; 2 broken input, validation error or refusal; 3 the registry or the cluster cannot be reached or fails; 4 access denied; 5 not found
