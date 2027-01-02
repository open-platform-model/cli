## ADDED Requirements

### Requirement: The command says what the next apply does

When a way back to another version than the one that ran ends well, `opm instance rollback` SHALL say that an apply of the revision that it left stops as long as its files are not changed. It SHALL never be stopped itself by the version being one that somebody went back from.

#### Scenario: The line at the end

- **WHEN** the command went from 4 to 2
- **THEN** the output says that an apply of revision 4 stops

#### Scenario: There already

- **WHEN** the version that was asked for runs already
- **THEN** the output does not say so

#### Scenario: Forward again by name

- **WHEN** somebody went back from 3 to 2, and then runs the command with the number 3
- **THEN** the version of 3 is applied
