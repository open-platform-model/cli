# Spec Delta

## MODIFIED Requirements

### Requirement: Status exits with code 5 when no resources are found

The command SHALL exit with code 5 (`ExitNotFound`) when no ModuleInstance record exists for the instance in the given namespace.

#### Scenario: No resources found

- **WHEN** the user runs `opm instance status nonexistent -n prod`
- **AND** no ModuleInstance record exists for it
- **THEN** the command SHALL print a "no resources found" message and exit with code 5

## ADDED Requirements

### Requirement: Status exits with code 2 when the controller does not report ready

For a controller-managed instance the command SHALL exit with code 2 unless the `Ready` condition describes the present spec and is `True`. An instance that was never applied SHALL exit 2, not 5.

#### Scenario: Never applied

- **WHEN** a controller-managed instance tracks no resource and its `Ready` condition is `False`
- **THEN** the command SHALL print its conditions and exit with code 2
