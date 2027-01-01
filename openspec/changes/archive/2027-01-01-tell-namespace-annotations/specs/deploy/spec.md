## MODIFIED Requirements

### Requirement: The prompt for a controller-managed instance without prune says the controller leaves the tracked resources running

For a controller-managed instance the prompt SHALL be the same with or without `--delete-data`, and SHALL say that the instance is controller-managed and what the controller does. When the answer of the capability `namespace-annotations` is no, it SHALL say that the controller leaves the tracked resources running, and what decided.

#### Scenario: Prompt for a controller-managed instance without prune

- **WHEN** the `spec.prune` of a controller-managed instance is not set and its `spec.dataPolicy` is `Delete`
- **THEN** the prompt SHALL say that the controller leaves its tracked resources running
- **AND** the prompt SHALL NOT say that PersistentVolumeClaims are deleted
