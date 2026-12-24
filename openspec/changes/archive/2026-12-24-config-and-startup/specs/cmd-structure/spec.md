# Spec Delta

## ADDED Requirements

### Requirement: An unknown subcommand is a usage error

A command group SHALL refuse a word that names none of its subcommands with exit code 1, naming the group and the nearest subcommand when one is near. A group without arguments SHALL print its help and exit 0, without reading the config file.

#### Scenario: A mistyped subcommand

- **WHEN** `opm module vett` is run
- **THEN** the command exits 1 and suggests `vet`

#### Scenario: A group alone

- **WHEN** `opm instance` is run
- **THEN** the help prints and the command exits 0
