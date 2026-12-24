# Spec Delta

## MODIFIED Requirements

### Requirement: --no-prune flag skips pruning

The `--no-prune` flag SHALL skip the pruning step entirely. Stale resources SHALL remain on the cluster. The inventory record SHALL be written with the current resource set and with every stale resource that is still in the cluster and still the instance's, so that a later apply without the flag prunes it and a delete removes it.

#### Scenario: No-prune leaves stale resources

- **WHEN** the stale set contains 2 resources
- **AND** `--no-prune` is set
- **THEN** no stale resources SHALL be deleted
- **AND** the inventory SHALL be written with the current entries and the 2 stale entries

#### Scenario: An object that another tool took over is not recorded

- **WHEN** a stale resource is now managed by another tool or belongs to another instance and `--no-prune` is set
- **THEN** the record SHALL NOT hold it

### Requirement: The record of an unfinished apply claims no full apply

The record of an apply that did not finish SHALL carry the module reference and the values of that apply, so that a retry or a controller that takes the instance over converges on them. It SHALL carry no digest of a last applied render, source or configuration, SHALL keep the time of the last full apply, and SHALL list the required contracts of both renders.

#### Scenario: No digest of a render that was not applied in full

- **WHEN** an apply fails on one resource of an instance with a record
- **THEN** the written status SHALL hold no `lastAppliedRenderDigest`
- **AND** it SHALL hold the `lastAppliedAt` the record held

### Requirement: A change to a fixed field names the field and the command

When the cluster refuses a change to a field that is fixed once the object exists, the line SHALL name the object and the field without the values the API server sends, and SHALL give the `kubectl delete` command, saying for a volume or a claim that data can be lost. For a definition or a namespace it SHALL give no such command and SHALL say what deleting it would delete. The system SHALL NOT delete such an object itself.

#### Scenario: A change to an immutable field

- **WHEN** the cluster answers that a field of a Job is immutable
- **THEN** one line SHALL name the Job, the field and the `kubectl delete` command
- **AND** no resource SHALL be deleted

#### Scenario: A fixed field of a CustomResourceDefinition

- **WHEN** the cluster answers that a field of a CustomResourceDefinition is immutable
- **THEN** the line SHALL NOT give a `kubectl delete` command

### Requirement: A missing namespace is one line with its remedy

When the namespace of the refused resources does not exist, one line SHALL say so for all of them and SHALL name the `kubectl create namespace` command, and `--create-namespace` only when it is the namespace of the instance.

#### Scenario: Missing namespace

- **WHEN** every resource is refused because the namespace of the instance does not exist
- **THEN** one line SHALL name the namespace and `--create-namespace`

## ADDED Requirements

### Requirement: A record keeps the earlier identity while objects may carry it

When the identity of an instance changed, the record of an unfinished apply, and a record that lists an object the render does not hold, SHALL keep the earlier identity in `status.previousInstanceUUID` beside the current one. Prune and delete SHALL accept both. A CRD without the field keeps the earlier identity alone.

#### Scenario: Delete after a failed apply that moved the instance

- **WHEN** an apply under a new identity fails part way and the instance is deleted
- **THEN** the objects of both identities SHALL be deleted

### Requirement: An apply that stops says what was refused and why it stopped

A refused resource SHALL be printed also when the apply then stops on another error. An apply that its deadline stopped SHALL say that it timed out, with the cause.

#### Scenario: Deadline

- **WHEN** the deadline of an apply passes while resources are applied
- **THEN** the closing line SHALL say that the apply timed out
