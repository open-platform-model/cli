## MODIFIED Requirements

### Requirement: Diff says of each orphan what apply does with it

`opm instance diff` SHALL list as orphaned what the instance tracks and the render does not hold, also for an empty render, and SHALL say of each whether the next apply removes it, keeps it or leaves it behind, by the rules apply uses. It SHALL accept `--no-prune` and `--delete-data`, which change the answer as they change apply. For a controller-managed instance the answer SHALL follow the answer of the capability `namespace-annotations` and `spec.dataPolicy`, and name what decided.

#### Scenario: Kept volume claim

- **WHEN** a tracked `PersistentVolumeClaim` is no longer rendered and `--delete-data` is not set
- **THEN** it SHALL be listed as kept, naming `--delete-data`

#### Scenario: Empty render

- **WHEN** the module renders nothing and the instance tracks resources
- **THEN** each SHALL be listed as orphaned

#### Scenario: The namespace protects

- **WHEN** a controller-managed instance has `status.prune` with `value: false` and `from: Namespace`
- **THEN** each orphan SHALL be listed as kept, naming `opmodel.dev/prune`
