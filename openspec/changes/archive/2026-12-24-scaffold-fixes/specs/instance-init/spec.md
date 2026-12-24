# Spec Delta

## ADDED Requirements

### Requirement: Init creates the parents of the target directory

`opm instance init` SHALL create the missing parents of the target directory. When init fails, it SHALL remove the parents that it created and that are empty.

#### Scenario: A nested directory

- **WHEN** `--dir deploy/web` is given and `deploy` does not exist
- **THEN** the package is written to `deploy/web`
