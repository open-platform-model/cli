## ADDED Requirements

### Requirement: The tree header shows the module path and its version apart

The header of the table output SHALL read `<instance> (<module path>, version <version>)`.

#### Scenario: A path with a major

- **WHEN** the module path ends in `@v0` and the version is `v0.1.2`
- **THEN** the header reads `(<path>@v0, version v0.1.2)`
