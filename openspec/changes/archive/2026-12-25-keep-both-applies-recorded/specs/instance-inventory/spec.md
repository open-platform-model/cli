# Spec Delta

## ADDED Requirements

### Requirement: An apply never replaces an inventory it has not seen

When the inventory in the cluster is not the one the apply read at its start, the apply SHALL record the union of both, with the next revision of the inventory in the cluster. A record that was deleted and created again SHALL count as another inventory. A change that leaves the inventory as it was SHALL NOT.

#### Scenario: Another apply records its objects in between

- **WHEN** two applies of one instance run at the same moment, and each renders an object that the other does not
- **THEN** the record SHALL list the objects of both

#### Scenario: Another field of the record changes in between

- **WHEN** an annotation of the `ModuleInstance` changes while an apply runs
- **THEN** the apply SHALL record its own objects and succeed

### Requirement: The status write names the version of the record it follows

The status write of an apply SHALL carry the `resourceVersion` that its spec write returned. When the record changed in between, the apply SHALL write the spec and the status again, a bounded number of times, and then fail.

#### Scenario: The record changes between the two writes

- **WHEN** another command writes the `ModuleInstance` between the spec write and the status write of an apply
- **THEN** the API server SHALL refuse the status write, and the apply SHALL write both again

### Requirement: An apply that met another render fails

When another command recorded another render or an unfinished apply of the instance while an apply ran, the apply SHALL exit 1 after it wrote the record, and SHALL say that the resources of both are recorded and that the apply to keep must run again. The record SHALL claim no digest of a full apply. When the render digest that the other command recorded is the digest of this apply, the apply SHALL succeed.

#### Scenario: The other apply had another render

- **WHEN** an apply finds at its end that another apply recorded another render digest since it started
- **THEN** it SHALL exit 1 and `status.lastAppliedRenderDigest` SHALL be empty

#### Scenario: The other apply had the same render

- **WHEN** two applies of the same render run at the same moment
- **THEN** both SHALL exit 0

#### Scenario: The instance was deleted in between

- **WHEN** another command deletes the instance while an apply runs
- **THEN** the apply SHALL record what it applied in a new `ModuleInstance` and exit 1

### Requirement: An apply does not trust a record that is being deleted

When the `ModuleInstance` of a CLI-managed instance has a deletion timestamp, an apply and its dry run SHALL stop before any change with exit code 1. When the deletion starts while the apply runs, the apply SHALL exit 1 after its last write. Both SHALL say to run the apply again when the `ModuleInstance` is gone.

#### Scenario: A finalizer holds a deleted record

- **WHEN** `opm instance apply` reads a `ModuleInstance` that is being deleted
- **THEN** it SHALL apply nothing and exit 1

#### Scenario: The deletion starts while the apply runs

- **WHEN** a delete of the `ModuleInstance` is accepted while an apply runs, and a finalizer holds the record
- **THEN** the apply SHALL exit 1
