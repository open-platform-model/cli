# provider-registration Specification

## Purpose

Defines what an apply and a diff that the CLI executes do with a `TransformerRegistration`: the CLI installs the software of a provider module, does not register it, and leaves a serving registration to the controller.

## Requirements

### Requirement: A CLI apply leaves a TransformerRegistration out

In CLI-executor mode, the CLI SHALL leave every rendered `TransformerRegistration` of the group `opmodel.dev` out of the apply: it SHALL NOT send it, SHALL NOT record it in the inventory or its digest, and SHALL NOT count it in the ownership guard, the summaries or `--wait`. Every other object SHALL be applied as usual, also in a cluster without the `TransformerRegistration` CRD or a controller. `lastAppliedRenderDigest` SHALL stay the digest of the whole render.

#### Scenario: Provider module is installed

- **WHEN** an apply renders a ConfigMap and a registration
- **THEN** the ConfigMap SHALL be applied and recorded
- **AND** the registration SHALL NOT be sent and SHALL NOT be in the inventory

#### Scenario: Only a registration

- **WHEN** the render holds only a registration
- **THEN** apply SHALL succeed, send no registration and record an empty inventory

### Requirement: A CLI apply says that the provider is not registered

When the render holds a registration and the apply is not refused, the CLI SHALL warn once that the module is a provider, that its software is installed but not registered, so that instances cannot use it as a provider, and that the controller registers it (`spec.owner: controller`). A dry run SHALL give the same warning.

#### Scenario: One warning

- **WHEN** an apply or a dry run renders two registrations
- **THEN** the warning SHALL appear once

### Requirement: A serving registration of the instance refuses the apply

When the render or the recorded inventory holds a registration, the CLI SHALL read the registration `<namespace>.<name>` once before the first write. When its `status.active` is true and it is not released by deletion, the CLI SHALL refuse the whole apply with exit code 2 and write nothing, also with `--no-prune` and on a dry run. No flag lifts the refusal.

#### Scenario: Serving registration

- **WHEN** the registration of the instance is active and the render holds a registration
- **THEN** apply SHALL exit 2 and nothing SHALL have been written

#### Scenario: Render no longer holds it

- **WHEN** only the recorded inventory holds the registration and it is active
- **THEN** apply SHALL exit 2 and nothing SHALL have been written

#### Scenario: No registration involved

- **WHEN** neither the render nor the recorded inventory holds a registration
- **THEN** the CLI SHALL read no registration

### Requirement: The serving check goes on only for an answer it can trust

When the CRD or the registration does not exist, or the registration does not serve, apply SHALL go on. When RBAC forbids the read, apply SHALL warn with the missing right and go on. Any other read error SHALL fail the apply before the first write.

#### Scenario: Read denied

- **WHEN** reading the registration is forbidden
- **THEN** apply SHALL warn with `get` on `transformerregistrations.opmodel.dev` and go on

#### Scenario: Read fails

- **WHEN** reading the registration fails with a server error
- **THEN** apply SHALL fail and nothing SHALL have been written

### Requirement: A recorded registration that does not serve is pruned

A registration in the recorded inventory that does not serve SHALL be a stale object of the next apply: pruned as any other, and kept in the cluster with `--no-prune`.

#### Scenario: Installed by an older CLI

- **WHEN** the recorded inventory holds a registration that does not serve
- **THEN** apply SHALL delete it and record an inventory without it

### Requirement: Diff leaves out what a CLI apply leaves out

`opm instance diff` of a CLI-owned instance, or of an instance with no record, SHALL NOT report a rendered registration. It SHALL NOT report a serving recorded registration as orphaned. For a controller-owned instance, diff SHALL compare the registration.

#### Scenario: CLI-owned instance

- **WHEN** a diff renders a registration for a CLI-owned instance
- **THEN** the registration SHALL NOT be reported as new or changed

#### Scenario: Controller-owned instance

- **WHEN** a diff renders a registration for a controller-owned instance that the cluster does not have
- **THEN** the registration SHALL be reported as new

### Requirement: Only a CLI apply and its diff leave a registration out

`opm module build`, `opm instance build` and `vet` SHALL print and check the registration. An apply to a controller-owned instance SHALL write its spec as before, and the controller applies the registration.

#### Scenario: Controller-owned apply

- **WHEN** an apply targets a controller-owned instance whose render holds a registration
- **THEN** the CLI SHALL write the spec and give no warning about the registration

### Requirement: The delete of a provider in use is refused

Before anything is written, `opm instance delete` SHALL look for instances that require a contract of a registration that names this instance as provider and that the platform may serve. When there is one, the delete SHALL be refused with exit code 2, naming each as `<namespace>/<name>`, also on a dry run. A controller-managed instance SHALL be refused also without `spec.prune`. An instance that is being deleted SHALL NOT count, unless its own delete is held for its users.

#### Scenario: Provider with a consumer

- **WHEN** another instance requires a contract of the registration
- **THEN** the delete SHALL exit 2, name that instance and write nothing

#### Scenario: A user appears before the registration is deleted

- **WHEN** an instance starts to use a CLI-owned provider after the first check
- **THEN** the delete SHALL exit 2 and delete nothing

#### Scenario: A user that is a held provider itself

- **WHEN** a user of the provider is being deleted and the controller holds it because others use it
- **THEN** the delete SHALL be refused and name that user

#### Scenario: A registration that is refused now

- **WHEN** the controller accepted the registration once and refuses it now
- **THEN** the registration has no users and the delete goes on

### Requirement: An incomplete check is said

When RBAC denies a read of the check, the delete SHALL say that the check was not complete and SHALL refuse only on what it read. Any other failed read, and a denied read of a registration that a CLI-owned record lists, SHALL fail the delete before the first write.

#### Scenario: Instances of one namespace only

- **WHEN** the user may not list instances in all namespaces
- **THEN** the delete SHALL say that only the namespace of the instance was checked

#### Scenario: The registration cannot be read

- **WHEN** reading the registration of the instance's name is forbidden and nothing records one
- **THEN** the delete SHALL say once that it could not check whether the instance is a provider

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

### Requirement: A skipped contract is no use of a provider

The delete check of a provider SHALL NOT count a contract that a CLI-owned instance records as skipped.

#### Scenario: Instance applied without the provider

- **WHEN** a CLI-owned instance was applied with the contract skipped, and the provider is deleted
- **THEN** that instance is not named as a user
