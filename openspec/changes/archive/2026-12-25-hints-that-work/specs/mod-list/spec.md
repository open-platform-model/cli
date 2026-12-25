## MODIFIED Requirements

### Requirement: List command default table output

The default output format SHALL be a table with columns: NAME, MODULE, OWNER, VERSION, STATUS, APPLIED. When `-A` is used, a NAMESPACE column SHALL be prepended. The APPLIED column is the time since the last apply, not the age of the object. Results SHALL be sorted alphabetically by instance name. The table SHALL use space-padded columns consistent with kubectl output conventions.

#### Scenario: Default table columns

- **WHEN** the user runs `opm instance list -n production`
- **THEN** the table SHALL have columns: NAME, MODULE, OWNER, VERSION, STATUS, APPLIED

#### Scenario: All-namespaces table columns

- **WHEN** the user runs `opm instance list -A`
- **THEN** the table SHALL have columns: NAMESPACE, NAME, MODULE, OWNER, VERSION, STATUS, APPLIED

#### Scenario: Sorted by name

- **WHEN** instances `zebra`, `alpha`, and `middle` exist
- **THEN** the table SHALL display them in order: `alpha`, `middle`, `zebra`
