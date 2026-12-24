## ADDED Requirements

### Requirement: A coordinate that is not one version names the wanted form

A coordinate without a version, or with one that is not `X.Y.Z` (with an optional `v`), SHALL be refused naming the form `<path>@X.Y.Z`.

#### Scenario: A major alone

- **WHEN** the check is given `<path>@v0`
- **THEN** it names `<path>@X.Y.Z` as the form it wants
