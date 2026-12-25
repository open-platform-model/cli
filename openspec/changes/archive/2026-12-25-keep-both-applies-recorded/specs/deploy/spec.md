# Spec Delta

## ADDED Requirements

### Requirement: A delete keeps a record that another command wrote

The delete of the `ModuleInstance` record of a CLI-managed instance SHALL carry the `resourceVersion` that the command read. When another command wrote the inventory since, the command SHALL keep the record, exit non-zero and say to run the delete again. A change that leaves the inventory as it was SHALL NOT keep the record.

#### Scenario: An apply finishes while a delete runs

- **WHEN** an apply records a new object after `opm instance delete` read the record
- **THEN** the `ModuleInstance` SHALL remain and list that object, and the command SHALL print no success line

#### Scenario: Another field changes while a delete runs

- **WHEN** an annotation of the `ModuleInstance` changes while `opm instance delete` runs
- **THEN** the command SHALL delete the `ModuleInstance`
