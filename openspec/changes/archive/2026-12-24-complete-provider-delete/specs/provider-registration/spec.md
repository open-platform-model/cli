# Spec Delta

## MODIFIED Requirements

### Requirement: An incomplete check is said

When RBAC denies a read of the check, the delete SHALL say that the check was not complete and SHALL refuse only on what it read. Any other failed read, and a denied read of a registration that a CLI-owned record lists, SHALL fail the delete before the first write.

#### Scenario: Instances of one namespace only

- **WHEN** the user may not list instances in all namespaces
- **THEN** the delete SHALL say that only the namespace of the instance was checked

#### Scenario: The registration cannot be read

- **WHEN** reading the registration of the instance's name is forbidden and nothing records one
- **THEN** the delete SHALL say once that it could not check whether the instance is a provider

### Requirement: A CLI delete removes the registration of its provider

The delete of a CLI-owned provider instance SHALL delete its registration when the delete verdict allows it. It SHALL remove the finalizer only with `--force-provider`, or when a read of the instances made just before is complete and finds no user. A registration that stays SHALL be named with the commands that remove it.

#### Scenario: Install again

- **WHEN** a CLI-owned provider was deleted with `--force-provider` by a user who may delete and patch registrations
- **THEN** no registration of it SHALL remain and the CLI SHALL be able to apply it again

#### Scenario: No right to delete it

- **WHEN** deleting the registration is forbidden
- **THEN** the delete SHALL name the registration and the commands that remove it

#### Scenario: A removal that fails

- **WHEN** deleting the registration fails for another reason than a denial on an unrecorded one
- **THEN** nothing of the instance SHALL be deleted, the record SHALL be kept and the command SHALL fail
