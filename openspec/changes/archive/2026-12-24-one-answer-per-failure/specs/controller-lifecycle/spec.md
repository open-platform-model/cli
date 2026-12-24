## MODIFIED Requirements

### Requirement: Catalog resolution failures map to the standard exit codes

When `opm controller install` will seed a Platform, resolution failures SHALL map to the CLI's standard exit codes: a catalog major with no selectable version is a validation refusal (exit 2) that names the flag which would select a prerelease, and an unreachable or unreadable registry is a connectivity failure (exit 3). A registry that refuses the caller (401 or 403) exits 4, and a controller module version that is not published exits 5.

#### Scenario: Unreadable registry is a connectivity failure

- **WHEN** the catalog registry is unreadable
- **THEN** the command SHALL exit 3 as a connectivity failure
- **AND** no controller resource SHALL have been created
