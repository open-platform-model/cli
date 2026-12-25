## ADDED Requirements

### Requirement: Diff compares with the dry run of the apply

For a resource that exists, `opm instance diff` SHALL compare the live object with the result of a server-side dry run of the apply, with the field manager and force of the real one. It SHALL name the keys of a Secret that differ and SHALL NOT print a value of a Secret. Without the right to patch a resource it SHALL warn that the comparison cannot show everything and compare only the fields the render holds. The exit code SHALL NOT change.

#### Scenario: A removed field

- **WHEN** the live object holds a field of the apply that the render no longer holds
- **THEN** the diff shows it

#### Scenario: A server default

- **WHEN** the dry run equals the live object
- **THEN** the diff shows no difference

#### Scenario: A removed Secret key

- **WHEN** a Secret key is removed
- **THEN** the diff names the key and prints no value
