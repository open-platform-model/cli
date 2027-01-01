## ADDED Requirements

### Requirement: Diff shows no change for a keep mark that was set by hand

`opm instance diff` SHALL compare an object whose render sets `opmodel.dev/keep` to another value than the mark that was set by hand without that annotation, because an apply leaves it. This SHALL hold with and without the right to send a dry run.

#### Scenario: Only the mark differs

- **WHEN** the module sets `false`, a person set `true`, and nothing else differs
- **THEN** the diff says that there are no differences

#### Scenario: No right to send a dry run

- **WHEN** the same diff runs for a user who may only read
- **THEN** it does not name the annotation

#### Scenario: A controller that is older than the mark

- **WHEN** the instance is managed by a controller that does not know the mark, which writes `false`
- **THEN** the diff shows the change to `false`

#### Scenario: The version of the controller cannot be read

- **WHEN** a controller manages the instance and the user may not read the `Platform`
- **THEN** the diff does not name the annotation

#### Scenario: The mark of an earlier version of the module

- **WHEN** only the CLI set the live value `true` and the render sets `false`
- **THEN** the diff shows the change to `false`
