## ADDED Requirements

### Requirement: Delete waits for the controller to let go

Before it reads the list of objects of a CLI-owned instance, `instance delete` SHALL wait, when a controller runs, until the `Ready` condition has the reason `ManagedExternally` at the present generation.

#### Scenario: Right after a change of owner

- **WHEN** the controller has not yet acknowledged the change
- **THEN** delete waits and then deletes by the list it reads afterwards

#### Scenario: No answer from a controller that took the instance over

- **WHEN** no acknowledgement comes within `--timeout`
- **THEN** delete fails and deletes nothing

#### Scenario: No controller

- **WHEN** no controller runs in the cluster
- **THEN** delete does not wait

#### Scenario: An instance the controller never took over

- **WHEN** no acknowledgement comes within 10 seconds
- **THEN** delete warns and goes on
