# Spec Delta

## MODIFIED Requirements

### Requirement: The spec values are the single unified values blob

On apply in CLI-executor mode, the CLI SHALL server-side-apply the CR spec with field manager `opm-cli`, containing: `spec.values` set to the single unified values blob that the render consumed. When that blob is empty, the CLI SHALL write no `spec.values`, which removes earlier values. An empty map nested in the values SHALL be stored as an empty map.

#### Scenario: Values are the unified blob

- **WHEN** applying with multiple `--values` files
- **THEN** `spec.values` SHALL contain the single unified result the render consumed, not the individual layers

#### Scenario: Values that become empty

- **WHEN** an instance whose record holds values is applied with an empty values map
- **THEN** the apply SHALL succeed and the record SHALL hold no values
