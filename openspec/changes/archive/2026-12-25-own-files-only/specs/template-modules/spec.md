# Spec Delta

## ADDED Requirements

### Requirement: Init removes only what it created

`opm module init` SHALL refuse a target at which anything exists, a dangling link included, and SHALL leave it. It SHALL build the module in a staging folder beside the target and rename it onto the target at the end, with mode 0755. On failure it SHALL remove the staging folder, and the parents it created only when they are empty.

#### Scenario: The target is a dangling link

- **WHEN** `opm module init --dir <link>` names a link to nothing
- **THEN** it SHALL fail and the link SHALL remain

#### Scenario: The scaffold fails

- **WHEN** the scaffold fails after the files are copied
- **THEN** nothing SHALL remain at the target or beside it
