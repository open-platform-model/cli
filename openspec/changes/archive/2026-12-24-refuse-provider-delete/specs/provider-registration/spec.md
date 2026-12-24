# Spec Delta

## ADDED Requirements

### Requirement: The delete of a provider in use is refused

Before anything is written, `opm instance delete` SHALL read the registrations that name the instance as provider and, for one that the platform may serve, the instances that require a contract it provides. When there is such an instance, the delete SHALL be refused with exit code 2, naming each as `<namespace>/<name>`, also on a dry run. A controller-managed instance without `spec.prune` SHALL NOT be refused.

#### Scenario: Provider with a consumer

- **WHEN** another instance requires a contract of the registration
- **THEN** the delete SHALL exit 2, name that instance and write nothing

### Requirement: An incomplete check is said

When RBAC denies a read of the check, the delete SHALL say that the check was not complete and SHALL refuse only on what it read. Any other failed read SHALL fail the delete before the first write.

#### Scenario: Instances of one namespace only

- **WHEN** the user may not list instances in all namespaces
- **THEN** the delete SHALL say that only the namespace of the instance was checked

### Requirement: --force-provider deletes a provider in use

`opm instance delete --force-provider` SHALL delete the provider and warn with the instances that use it. For a controller-managed instance it SHALL set the annotation `opmodel.dev/force-provider-delete: "true"` before the delete. The flags `--yes` and `--force` SHALL NOT have this effect.

#### Scenario: Forced delete of a controller-managed provider

- **WHEN** `--force-provider` is given for a controller-managed instance
- **THEN** the annotation SHALL be set before the `ModuleInstance` is deleted

### Requirement: A delete the controller holds says what blocks it

When the wait for a controller-managed delete ends and the instance or its registration carries a `DependentsRemain` condition, the error SHALL give its message.

#### Scenario: Older controller

- **WHEN** the controller holds the registration and the wait times out
- **THEN** the error SHALL name the message of its condition

### Requirement: A CLI delete removes the registration of its provider

The delete of a CLI-owned provider instance SHALL delete its registration. It SHALL remove the controller's finalizer only with `--force-provider`, or when every instance was checked and none uses it. A registration that stays SHALL be named with the commands that remove it.

#### Scenario: Install again

- **WHEN** a CLI-owned provider was deleted with `--force-provider` by a user who may delete and patch registrations
- **THEN** no registration of it SHALL remain and the CLI SHALL be able to apply it again

#### Scenario: No right to delete it

- **WHEN** deleting the registration is forbidden
- **THEN** the delete SHALL name the registration and the commands that remove it
