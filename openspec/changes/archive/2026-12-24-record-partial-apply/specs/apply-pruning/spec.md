# Spec Delta

## REMOVED Requirements

### Requirement: No prune and no inventory write on apply failure

**Reason**: Without a record, the objects that a failed apply created are unknown to `status`, `list` and `delete`.

**Migration**: Requirement "A failed or interrupted apply prunes nothing and records what it applied".

## ADDED Requirements

### Requirement: A failed or interrupted apply prunes nothing and records what it applied

If any resource fails to apply, or the apply is stopped by SIGINT, SIGTERM or a failure after some resources were applied, the system SHALL NOT prune stale resources, SHALL write the inventory record with every entry the record held plus every resource that was applied, and SHALL exit with an error. A resource the guard let go SHALL NOT be in that record.

#### Scenario: Partial apply failure skips prune

- **WHEN** 3 of 5 resources apply successfully and 2 fail
- **THEN** no stale resources SHALL be pruned
- **AND** the inventory record SHALL hold the previous entries and the 3 applied resources
- **AND** the command SHALL exit with an error

#### Scenario: A first apply with a refused object is still deletable

- **WHEN** the first apply of an instance creates two resources and the cluster refuses a third
- **THEN** a record SHALL be written that holds the two resources
- **AND** `opm instance delete` SHALL remove them

#### Scenario: Interrupted apply records what it applied

- **WHEN** SIGINT or SIGTERM arrives while the resources are applied
- **THEN** no further resource SHALL be sent and no resource SHALL be pruned
- **AND** the record SHALL hold what was applied
- **AND** the command SHALL exit with an error that says the apply was interrupted

### Requirement: A signal stops the apply after the request in flight

After SIGINT or SIGTERM, the request in flight SHALL finish, no further resource SHALL be sent, and the record write SHALL be bounded in time. A second signal SHALL end the process at once.

#### Scenario: Nothing is sent after a signal

- **WHEN** SIGTERM arrives while the first of three resources is applied
- **THEN** the other two SHALL NOT be sent

### Requirement: An apply that added nothing writes no record

When an unfinished apply applied nothing that the record does not already say, the record SHALL NOT be written.

#### Scenario: Every resource refused

- **WHEN** the cluster refuses every resource of an apply
- **THEN** the record SHALL NOT be written

### Requirement: The record of an unfinished apply claims no full apply

The record of an apply that did not finish SHALL carry the module reference and the values of that apply, so that a retry or a controller that takes the instance over converges on them. It SHALL carry no digest of a last applied render, source or configuration, SHALL keep the time of the last full apply, SHALL keep the instance identity the record held when it held one, and SHALL list the required contracts of both renders.

#### Scenario: No digest of a render that was not applied in full

- **WHEN** an apply fails on one resource of an instance with a record
- **THEN** the written status SHALL hold no `lastAppliedRenderDigest`
- **AND** it SHALL hold the `lastAppliedAt` and the instance identity the record held

### Requirement: A refused object is reported once, with its remedy

Each resource the cluster refuses SHALL be reported on one line, once.

#### Scenario: Refused once

- **WHEN** the cluster refuses one of two resources
- **THEN** the refusal SHALL appear on one line

### Requirement: A missing namespace is one line with its remedy

When the namespace of the refused resources does not exist, one line SHALL say so for all of them and SHALL name `--create-namespace` and the `kubectl create namespace` command.

#### Scenario: Missing namespace

- **WHEN** every resource is refused because the namespace does not exist
- **THEN** one line SHALL name the namespace and `--create-namespace`

### Requirement: A change to a fixed field names the field and the command

When the cluster refuses a change to a field that is fixed once the object exists, the line SHALL name the object and the field and SHALL give the `kubectl delete` command, without the values the API server sends; for a `PersistentVolumeClaim` it SHALL say that the data is deleted. The system SHALL NOT delete such an object itself.

#### Scenario: A change to an immutable field

- **WHEN** the cluster answers that a field of a Job is immutable
- **THEN** one line SHALL name the Job, the field and the `kubectl delete` command
- **AND** no resource SHALL be deleted

### Requirement: The closing line says what the apply did

Each resource a real apply prunes SHALL be listed with the status `pruned`. A successful apply SHALL end with one success line, which SHALL NOT say that the instance is up to date when a resource was pruned, and SHALL count the pruned resources. An apply of an empty render SHALL end with such a line too. A failed apply SHALL end with one line that counts the refused and the applied resources and SHALL NOT say that resources were applied successfully.

#### Scenario: A pruned resource is named and counted

- **WHEN** an apply leaves every rendered resource unchanged and prunes one stale resource
- **THEN** the output SHALL list that resource as `pruned`
- **AND** the success line SHALL count one pruned resource and SHALL NOT say up to date

#### Scenario: A failed apply claims no success

- **WHEN** one of two resources is refused
- **THEN** the closing line SHALL say that 1 of 2 was refused
- **AND** no line SHALL say that resources were applied successfully

### Requirement: A dry run says what would happen

A dry run SHALL word each resource as what would happen: `would create`, `would configure` or `unchanged`, and `would delete` for `opm instance delete --dry-run`.

#### Scenario: A dry run says what would happen

- **WHEN** `opm instance apply --dry-run` runs for a resource that does not exist
- **THEN** the output SHALL list it as `would create`

## MODIFIED Requirements

### Requirement: --no-prune flag skips pruning

The `--no-prune` flag SHALL skip the pruning step entirely. Stale resources SHALL remain on the cluster. The inventory record SHALL be written with the current resource set and with every stale resource that is still in the cluster, so that a later apply without the flag prunes it and a delete removes it.

#### Scenario: No-prune leaves stale resources

- **WHEN** the stale set contains 2 resources
- **AND** `--no-prune` is set
- **THEN** no stale resources SHALL be deleted
- **AND** the inventory SHALL be written with the current entries and the 2 stale entries

### Requirement: The apply flow prunes only after every apply succeeded

After the steps of "The apply flow reads, checks and applies before it prunes", the apply flow SHALL follow this sequence: (7a) if all applied successfully, prune the stale resources the delete verdict allows, judged with the instance identity the record held, (7b) if any apply failed, record what was applied and exit with an error, (8) write the record ("The apply flow writes the record last"), (9) exit with an error if a delete of 7a failed.

#### Scenario: Normal apply with pruning

- **WHEN** a module is applied with changes from a previous apply
- **THEN** the system SHALL render, compute digest and change ID, read inventory, compute stale, run the ownership guard, apply resources, prune stale, and write inventory in order
