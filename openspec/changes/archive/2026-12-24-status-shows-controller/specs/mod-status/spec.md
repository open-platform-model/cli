# Spec Delta

## ADDED Requirements

### Requirement: The controller's Ready condition decides the headline of a controller-managed instance

For an instance whose `spec.owner` is not `cli`, `opm instance status` SHALL report `NotReady` unless the `Ready` condition describes the present spec and is `True`, whatever the health of the tracked resources. It SHALL print the reason and message and the conditions, and SHALL show the applied version beside the wanted one when they differ. Structured output SHALL add a `controller` object and SHALL keep every other field.

#### Scenario: The controller reports a failure

- **WHEN** the `Ready` condition is `False` with reason `RenderFailed` and every tracked resource is healthy
- **THEN** the status SHALL be `NotReady` with that reason and message
- **AND** `aggregateStatus` SHALL be `NotReady`

### Requirement: A condition of an older spec is waited for

When no `Ready` condition describes the present generation of the instance, `opm instance status` SHALL say that it is waiting for the controller and SHALL mark older conditions as about an earlier spec.

#### Scenario: Spec changed and not yet reconciled

- **WHEN** the `Ready` condition is `True` for an older generation
- **THEN** the status SHALL be `NotReady` and SHALL say that it waits for the controller

### Requirement: An instance that tracks no resource is shown

`opm instance status` SHALL show an instance with a record and no tracked resource with 0 resources, and SHALL NOT report it as not found. Such an instance of the CLI SHALL be `Ready`.

#### Scenario: Empty instance of the CLI

- **WHEN** a CLI-owned record tracks no resource
- **THEN** the status SHALL be `Ready` with 0 resources
