## ADDED Requirements

### Requirement: opm instance diff renders a controller-owned instance with the controller runtime name

`opm instance diff` SHALL read the ModuleInstance of the instance before it renders. When the ModuleInstance exists and its `spec.owner` is not `cli`, the command SHALL render with the controller runtime name (`opm-controller`). With no ModuleInstance, or with `spec.owner: cli`, it SHALL render with the cli runtime name (`opm-cli`), as before.

#### Scenario: Controller-owned instance shows no managed-by change

- **WHEN** the ModuleInstance of the instance has no `spec.owner`
- **AND** its live objects carry `app.kubernetes.io/managed-by: opm-controller`
- **AND** the instance file renders the same objects
- **THEN** `opm instance diff` SHALL print `No differences found` and exit 0

#### Scenario: Instance owned by the cli renders as the cli

- **WHEN** the ModuleInstance of the instance has `spec.owner: cli`
- **THEN** every rendered object SHALL carry `app.kubernetes.io/managed-by: opm-cli`

#### Scenario: Instance with no ModuleInstance renders as the cli

- **WHEN** no ModuleInstance of the instance exists
- **THEN** every rendered object SHALL carry `app.kubernetes.io/managed-by: opm-cli`

### Requirement: opm instance diff warns and renders as the cli when it cannot read the ModuleInstance

When the read of the ModuleInstance fails with an error other than NotFound, `opm instance diff` SHALL print a warning that names the ModuleInstance and the cause and says that the managed-by label in the diff may be wrong, SHALL render with the runtime name of the cli, and SHALL NOT change its exit code for that failure.

#### Scenario: Forbidden read of the ModuleInstance

- **WHEN** the read of the ModuleInstance fails with Forbidden
- **AND** every rendered resource is read and equals its live object
- **THEN** the command SHALL warn that it could not read the owner and that the managed-by label may be wrong
- **AND** SHALL print `No differences found` and exit 0
