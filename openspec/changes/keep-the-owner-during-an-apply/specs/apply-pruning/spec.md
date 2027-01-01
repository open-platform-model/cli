## MODIFIED Requirements

### Requirement: A failed or interrupted apply prunes nothing and records what it applied

If any resource fails to apply, or the apply is stopped by SIGINT, SIGTERM or a failure after some resources were applied, the system SHALL NOT prune stale resources, SHALL write the inventory record with every entry the record held plus every resource that was applied, and SHALL exit with an error. A resource the guard let go SHALL NOT be in that record. When the instance got another owner in the meantime, the record SHALL NOT be written.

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

#### Scenario: The controller got the instance before the apply failed

- **WHEN** an instance moves to the controller while an apply of the CLI runs, and the cluster refuses an object of that apply
- **THEN** the record SHALL stay as the move left it
- **AND** the command SHALL exit with an error that names both
