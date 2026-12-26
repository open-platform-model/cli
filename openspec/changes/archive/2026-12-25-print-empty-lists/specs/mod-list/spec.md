## ADDED Requirements

### Requirement: An empty result is an empty list in structured output

With `-o json` or `-o yaml`, a command that prints a list SHALL print an empty list when there is nothing to list, and no sentence on standard output.

#### Scenario: No instance

- **WHEN** `opm instance list -o json` or `-o yaml` finds no instance
- **THEN** standard output is `[]` and the exit code is 0

#### Scenario: A render of nothing

- **WHEN** `instance build` or `module build` renders no resource
- **THEN** standard output is `[]`
