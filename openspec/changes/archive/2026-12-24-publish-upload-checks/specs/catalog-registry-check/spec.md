# Spec Delta

## ADDED Requirements

### Requirement: A published build of another kind is a finding

`opm catalog registry check` SHALL report a finding and exit 2 when the fetched build states a `kind` other than `Catalog`.

#### Scenario: A module is checked

- **WHEN** the coordinate names a published module
- **THEN** the report holds a finding that names both kinds
