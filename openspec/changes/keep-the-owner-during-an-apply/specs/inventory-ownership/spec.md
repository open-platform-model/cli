## ADDED Requirements

### Requirement: An apply never takes a move back

When an instance got another owner since an apply read it, the apply SHALL write neither the spec nor the status of the `ModuleInstance`, SHALL say who looks after the instance now, and SHALL exit 1. This SHALL hold for a move in either direction, for every write of the record, and also when the owner changes between the read and the write. No other requirement to write the record SHALL apply then. A `ModuleInstance` without `spec.owner` SHALL count as one of the controller.

#### Scenario: The move comes while the objects are applied

- **WHEN** an instance moves to the controller while `opm instance apply` applies its objects
- **THEN** `spec.owner`, `spec.serviceAccountName`, `spec.prune`, `spec.module`, `spec.values` and the status are as the move and the controller left them, and the command exits 1

#### Scenario: The move comes between the read and the write of the record

- **WHEN** the owner changes after the apply looked at it for the last time and before its write arrives
- **THEN** the API server refuses the write, and the command ends in the same way

#### Scenario: The move comes between the two writes of the record

- **WHEN** the owner changes after the spec write of the apply and before its status write
- **THEN** the status is not written, and the command ends in the same way

#### Scenario: The CLI gets the instance

- **WHEN** an instance of the controller moves to the CLI after `opm instance apply` read it and before it writes the spec
- **THEN** `spec.owner` is still `cli`, the spec is not written, and the command exits 1

#### Scenario: There and back

- **WHEN** the instance moves to the controller and back to the CLI while an apply runs
- **THEN** the apply records its objects as it does today

#### Scenario: Another field changes

- **WHEN** another field of the `ModuleInstance` changes while an apply runs, and the owner does not
- **THEN** the apply records its objects and succeeds

#### Scenario: The owner cannot be read

- **WHEN** the read of the `ModuleInstance` before the record write fails
- **THEN** the record is not written, and the command fails as it does when the record write fails

#### Scenario: The owner cannot be read before the prune

- **WHEN** the read of the `ModuleInstance` before the prune fails
- **THEN** nothing is pruned, and the command exits with an error

### Requirement: An apply looks at the owner before it changes or deletes an object

An apply of the CLI SHALL read the owner again right before its first change and right before it prunes. When the instance has another owner by then, it SHALL change nothing, or prune nothing.

#### Scenario: The move comes during the checks

- **WHEN** the instance moves to the controller before the first object is applied
- **THEN** no object is changed, and the command says that nothing was changed and exits 1

#### Scenario: The move comes before the prune

- **WHEN** the instance moves to the controller while objects are applied, and the apply would prune an object that its render does not have
- **THEN** that object stays

### Requirement: An apply that met a move says what it left behind

The error SHALL say how many objects were applied, SHALL name each object that this apply created and that the `ModuleInstance` does not list, and SHALL say that another `opm instance apply` gives this version to the present owner.

#### Scenario: A new object

- **WHEN** the apply created a ConfigMap that the earlier version did not have, and the instance moved in the meantime
- **THEN** the error names the ConfigMap as an object that no record lists

#### Scenario: Another apply repairs it

- **WHEN** the same `opm instance apply` runs again after the move to the controller
- **THEN** it writes its module and values into the `ModuleInstance`, the controller applies them, and the object is recorded
