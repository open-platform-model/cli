## REMOVED Requirements

### Requirement: The CLI never changes an instance's `spec.owner`

**Reason**: `opm instance handoff` moves an instance between the CLI and the controller.

**Migration**: None. Every other command still leaves the owner as it is.

## ADDED Requirements

### Requirement: Only `opm instance handoff` changes an instance's `spec.owner`

`opm instance handoff` SHALL be the only command that changes the `spec.owner` of an existing instance. `apply` SHALL write `cli` when it creates an instance and restate the existing value otherwise.

#### Scenario: An apply leaves the owner

- **WHEN** `opm instance apply` runs for an instance with `spec.owner: controller`
- **THEN** `spec.owner` is still `controller` afterwards

### Requirement: The wait for a reconcile goes on while the controller is at work

The wait for the controller to reconcile a written spec SHALL go on while `Ready` is `Unknown` for that generation, bounded by the time limit, unless the reason is `ManagedExternally`, which says that the controller will not apply the instance.

#### Scenario: The controller has begun

- **WHEN** `Ready` is `Unknown` with the reason `Progressing` for the awaited generation, and becomes `True` within the time limit
- **THEN** the command reports success

#### Scenario: The controller does not finish

- **WHEN** `Ready` is still `Unknown` with the reason `Progressing` when the time is up
- **THEN** the command fails and says that it timed out

#### Scenario: The instance is no longer the controller's

- **WHEN** `Ready` is `Unknown` with the reason `ManagedExternally` for the awaited generation
- **THEN** the wait ends at once, and not as a success
