## ADDED Requirements

### Requirement: A delete claims only what it checked

`opm instance delete` without `--wait` SHALL say that the cluster accepted the delete and that a resource with a finalizer stays. Only a delete that waited SHALL say that all resources have been deleted.

#### Scenario: No wait

- **WHEN** a CLI-owned instance is deleted without `--wait`
- **THEN** the output does not say that all resources have been deleted
