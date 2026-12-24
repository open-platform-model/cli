# Spec Delta

## MODIFIED Requirements

### Requirement: The record of an unfinished apply claims no full apply

The record of an apply that did not finish SHALL carry the module reference and the values of that apply, so that a retry or a controller that takes the instance over converges on them. It SHALL write the digests of a last applied render, source and configuration as empty, over any other writer's value, SHALL keep the time of the last full apply, and SHALL list the required contracts of both renders.

#### Scenario: No digest of a render that was not applied in full

- **WHEN** an apply fails on one resource of an instance with a record
- **THEN** the written status SHALL hold an empty `lastAppliedRenderDigest`
- **AND** it SHALL hold the `lastAppliedAt` the record held

### Requirement: A record keeps the earlier identity while objects may carry it

When the identity of an instance changed, the record of an unfinished apply, and a record that lists an object the render does not hold, SHALL keep the earlier identity in `status.previousInstanceUUID` beside the current one. Prune and delete SHALL accept both. Whether the CRD has the field SHALL be read from its schema; without it the record keeps the earlier identity alone. A failed write SHALL NOT be retried with one identity less.

#### Scenario: Delete after a failed apply that moved the instance

- **WHEN** an apply under a new identity fails part way and the instance is deleted
- **THEN** the objects of both identities SHALL be deleted
