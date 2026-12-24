# Spec Delta

## MODIFIED Requirements

### Requirement: A tracked resource is deleted only when its live labels and annotation show the instance owns it

`opm instance delete` SHALL delete each tracked resource only when its live `app.kubernetes.io/managed-by` label carries an OPM value, its `module-instance.opmodel.dev/uuid` label matches one of the instance's recorded UUIDs, and its `opmodel.dev/adopt` annotation does not name another instance. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance").

#### Scenario: Ownership conditions for the delete

- **WHEN** `opm instance delete` re-reads a tracked resource
- **THEN** it SHALL delete the resource only when the live `app.kubernetes.io/managed-by` label carries an OPM value, its `module-instance.opmodel.dev/uuid` label matches one of the instance's recorded UUIDs, and its `opmodel.dev/adopt` annotation does not name another instance
