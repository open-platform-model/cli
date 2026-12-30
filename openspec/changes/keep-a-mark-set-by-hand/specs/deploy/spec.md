## ADDED Requirements

### Requirement: The command that marks an owner overwrites a value that is there

When the object that the question of a delete gives a `kubectl annotate` command for carries `opmodel.dev/keep` already, the command SHALL end with `--overwrite`. For any other object it SHALL NOT.

#### Scenario: The owner carries false

- **WHEN** a claim goes with an object that carries `opmodel.dev/keep=false`
- **THEN** the command ends with `opmodel.dev/keep=true --overwrite`

#### Scenario: The owner has no annotation

- **WHEN** the object carries no such annotation
- **THEN** the command ends with `opmodel.dev/keep=true`
