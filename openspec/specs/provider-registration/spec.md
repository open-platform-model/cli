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
