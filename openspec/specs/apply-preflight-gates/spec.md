## Purpose

The gate battery that runs on the CLI's real (non-dry-run) apply path before any resource is written: CRD presence, CRD field-presence floor, controller-version ceiling, and the status-RBAC pre-flight. Enhancement 0006 ("CRD/operator version skew: CLI-≥-cluster invariant, gate-only (CRD field-presence floor + operator-version ceiling via `Platform.status`); resolves OQ4", "No `--install-crds` flag; missing CRDs fail with a hint to run `opm install crds`; resolves OQ7", "Status-subresource RBAC (opt-in `--rbac` emission + a pre-flight access check, both as edge-case safety nets); resolves OQ3" and "Slice B2 ships install/uninstall only: the missing-CRD apply gate moves to C1; the CLI-wide field manager constant becomes `opm-cli` in B2") — these gates give the `ModuleInstance` CRD its role as a hard prerequisite for CLI apply.

## Requirements

### Requirement: Missing-CRD gate with install hint

Before applying any resource, the CLI SHALL verify the `moduleinstances.opmodel.dev` CustomResourceDefinition exists. When absent, apply SHALL fail with the one-line hint: `ModuleInstance CRD not found — run 'opm controller install --crds-only'`, and do nothing else.

#### Scenario: CRD absent

- **WHEN** `opm instance apply` runs against a cluster without the ModuleInstance CRD
- **THEN** the command SHALL exit non-zero with the install hint
- **AND** no resource SHALL have been applied

### Requirement: CRD field-presence floor

Before applying, the CLI SHALL verify the installed `ModuleInstance` CRD's served storage-version schema contains the `spec.owner` and `status.inventory` properties. When either is missing, apply SHALL refuse with: `ModuleInstance CRD is missing required fields — run 'opm controller install --crds-only'`.

#### Scenario: Outdated CRD refused

- **WHEN** the installed CRD schema lacks `spec.owner`
- **THEN** apply SHALL exit non-zero with the missing-fields error before any resource is applied

#### Scenario: Current CRD passes

- **WHEN** the installed CRD schema contains both `spec.owner` and `status.inventory`
- **THEN** the floor gate SHALL pass silently

### Requirement: Status-RBAC pre-flight

In CLI-executor mode, before applying any resource, the CLI SHALL issue a `SelfSubjectAccessReview` for `patch` on `moduleinstances/status` in the target namespace. On denial, apply SHALL abort with an actionable error explaining that inventory cannot be recorded and naming the remedies (grant `moduleinstances/status`, or `opm controller install --crds-only --rbac`). The pre-flight guarantees resources are never deployed without a recordable inventory.

#### Scenario: Denied status access aborts before apply

- **WHEN** the SSAR reports `patch moduleinstances/status` is denied
- **THEN** apply SHALL exit non-zero before any resource is applied
- **AND** the error SHALL name the `--rbac` remedy

#### Scenario: Allowed status access proceeds silently

- **WHEN** the SSAR reports the access is allowed
- **THEN** apply SHALL proceed with no additional output

### Requirement: Before applying, the CLI compares the controller version of the `Platform` to its own version on MAJOR.MINOR only

Before applying, the CLI SHALL read the cluster-scoped singleton `Platform` and compare `status.controllerVersion` to its own version on MAJOR.MINOR only: the patch number, the prerelease suffix and any build metadata SHALL be ignored on both sides, because the CLI and the controller share MAJOR.MINOR and release patches and prerelease counters independently.

**Source**: enhancement 0021 ("The CLI's ceiling on controller versions compares `MAJOR.MINOR` only").

#### Scenario: Newer prerelease counter on the same line passes

- **WHEN** `status.controllerVersion` is `1.0.0-beta.3` and the CLI version is `1.0.0-beta.2`
- **THEN** the ceiling check SHALL pass and apply SHALL proceed

#### Scenario: Beta controller against an alpha CLI of the same line passes

- **WHEN** `status.controllerVersion` is `1.0.0-beta.1` and the CLI version is `1.0.0-alpha.27`
- **THEN** the ceiling check SHALL pass and apply SHALL proceed

#### Scenario: Newer controller patch passes

- **WHEN** `status.controllerVersion` is `1.0.4` and the CLI version is `1.0.1`
- **THEN** the ceiling check SHALL pass and apply SHALL proceed

### Requirement: Apply refuses with an upgrade-the-CLI error when the controller's MAJOR.MINOR is greater than the CLI's MAJOR.MINOR

If the controller's MAJOR.MINOR is greater than the CLI's MAJOR.MINOR, apply SHALL refuse with an error telling the user to upgrade the CLI; the error SHALL name both full versions as read. (Requirement: Before applying, the CLI compares the controller version of the `Platform` to its own version on MAJOR.MINOR only)

**Source**: enhancement 0021 ("The CLI's ceiling on controller versions compares `MAJOR.MINOR` only").

#### Scenario: Older CLI refused

- **WHEN** `status.controllerVersion` is `1.2.0` and the CLI version is `1.1.0`
- **THEN** apply SHALL exit non-zero with an upgrade-the-CLI error

#### Scenario: Newer controller minor refused

- **WHEN** `status.controllerVersion` is `1.1.0` (or `1.1.0-beta.1`) and the CLI version is `1.0.0`
- **THEN** apply SHALL exit non-zero with an upgrade-the-CLI error naming both versions

### Requirement: The controller-version ceiling check is skipped when the Platform or the field is absent or when reading the Platform fails due to RBAC

If the Platform or the field is absent, the check SHALL be skipped (solo cluster semantics). If reading the Platform fails due to RBAC, the check SHALL be skipped with a warning (a namespace-scoped user must remain able to apply). (Requirement: Before applying, the CLI compares the controller version of the `Platform` to its own version on MAJOR.MINOR only)

**Source**: enhancement 0021 ("The CLI's ceiling on controller versions compares `MAJOR.MINOR` only").

#### Scenario: Solo cluster skips the ceiling

- **WHEN** no `Platform` CR exists or `status.controllerVersion` is absent
- **THEN** the ceiling check SHALL be skipped and apply SHALL proceed

#### Scenario: Platform read denied degrades to warning

- **WHEN** reading the `Platform` returns a forbidden error
- **THEN** the ceiling check SHALL be skipped with a warning and apply SHALL proceed

### Requirement: The controller-version ceiling check is skipped with a warning when the CLI version or the controller version is not valid semver

If the CLI's own version is not valid semver (dev build), the check SHALL be skipped with a warning. If the controller version is not valid semver, the check SHALL be skipped with a warning. (Requirement: Before applying, the CLI compares the controller version of the `Platform` to its own version on MAJOR.MINOR only)

**Source**: enhancement 0021 ("The CLI's ceiling on controller versions compares `MAJOR.MINOR` only").

#### Scenario: Dev build skips with warning

- **WHEN** the CLI version is `dev`
- **THEN** the ceiling check SHALL be skipped and a warning SHALL be printed

### Requirement: The instance apply that `opm controller install` performs for the controller's own instance skips the controller-version ceiling check

The instance apply that `opm controller install` performs for the controller's own instance SHALL skip this check, because install replaces the controller the Platform reports rather than driving it; install applies the same `MAJOR.MINOR` rule to the controller version of the module it installs instead (see the `controller-lifecycle` capability). (Requirement: Before applying, the CLI compares the controller version of the `Platform` to its own version on MAJOR.MINOR only)

**Source**: enhancement 0021 ("The CLI's ceiling on controller versions compares `MAJOR.MINOR` only").

#### Scenario: Older CLI repairs a newer controller

- **WHEN** `Platform/cluster` reports `status.controllerVersion` `1.1.0`, the CLI is `1.0.0`, and `opm controller install` targets a module that deploys controller `1.0.2`
- **THEN** no ceiling refusal occurs and install proceeds

### Requirement: Every other apply keeps the controller-version ceiling check and the controller's instance still runs the CRD gates

Every other apply SHALL keep the check, and the CRD-presence and CRD field-floor gates SHALL still run for the controller's instance. (Requirement: The instance apply that `opm controller install` performs for the controller's own instance skips the controller-version ceiling check)

**Source**: enhancement 0021 ("The CLI's ceiling on controller versions compares `MAJOR.MINOR` only").

#### Scenario: Ordinary apply against the same cluster still refused

- **WHEN** the same CLI runs `opm instance apply` for any other instance against that cluster
- **THEN** apply SHALL exit non-zero with the upgrade-the-CLI error

### Requirement: The gates run in a fixed order, all before the first resource write

The gates SHALL run in the order: CRD presence, CRD field floor, controller-version ceiling (skipped only for the controller's own instance during `opm controller install`), ownership resolution, status-RBAC pre-flight, the ownership guard over every rendered resource (capability `apply-pruning`), the provider upgrade gate for a render that holds a `TransformerRegistration`, all before the first resource write.

#### Scenario: Gates precede all writes

- **WHEN** any gate fails during `opm instance apply`
- **THEN** zero resources SHALL have been created or modified in the cluster

### Requirement: Dry-run applies skip four gates and still resolve ownership and run the ownership guard

Dry-run applies SHALL skip the CRD presence, CRD field floor, controller-version ceiling and status-RBAC gates (they write nothing those gates protect). A dry run SHALL still resolve ownership and SHALL still run the ownership guard, so that it previews the refusal of the real run (capability `apply-pruning`). It SHALL also run the provider upgrade gate.

#### Scenario: Dry-run skips gates

- **WHEN** `opm instance apply --dry-run` runs against a cluster without the ModuleInstance CRD
- **THEN** the render SHALL be produced without the missing-CRD error

#### Scenario: Dry-run runs the ownership guard

- **WHEN** `opm instance apply --dry-run` runs and a rendered resource exists without an OPM managed-by label
- **THEN** the dry run SHALL report the refusal of the ownership guard and SHALL exit 1

### Requirement: A provider upgrade that would strand instances is refused before the first write

An apply in CLI-executor mode SHALL judge a rendered `TransformerRegistration` that changes the stored one with `opm/registration` before the first write, against the platform recorded on `Platform.status.registry`. When the claim would be refused and instances require a contract of the accepted, active stored claim, apply SHALL exit 2, write nothing and name the instances. No flag lifts it.

#### Scenario: Refused upgrade with dependents

- **WHEN** an upgrade of an active provider renders a claim that the check refuses and an instance requires a contract of the provider
- **THEN** apply SHALL exit 2 and name the instance
- **AND** nothing SHALL have been written

#### Scenario: Refused claim without dependents

- **WHEN** the check refuses the claim and no instance loses a contract, as on a first install
- **THEN** apply SHALL warn that the controller will refuse the registration and why, and go on

#### Scenario: Accepted claim

- **WHEN** the check accepts the claim
- **THEN** apply SHALL go on without a warning

### Requirement: An unchanged claim is not judged

When the `catalog`, `version`, `provides` and `providerRef` of the rendered claim equal those of the stored claim, with versions compared without a leading `v`, the CLI SHALL NOT judge it, and SHALL fetch no catalog and build no platform for it.

#### Scenario: Unchanged provider is applied again

- **WHEN** an apply renders the stored claim unchanged and the check would refuse it
- **THEN** apply SHALL proceed without a refusal or a warning

### Requirement: A claim that drops a required contract is refused

When the rendered claim leaves out a contract of the stored claim that an instance requires, the CLI SHALL refuse the apply in the same way, before it fetches the catalog.

#### Scenario: Shrinking provides

- **WHEN** the rendered claim drops a contract that an instance requires
- **THEN** apply SHALL exit 2, name the contract and the instance, and write nothing

### Requirement: A render that drops a recorded claim is refused

When the recorded inventory holds a `TransformerRegistration` that the render no longer holds, the stored claim is accepted and active, and instances require a contract of its `provides`, the CLI SHALL refuse the apply with exit code 2 and write nothing, also with `--no-prune`, without a catalog fetch.

#### Scenario: Provider module no longer renders its claim

- **WHEN** an apply renders no claim, the recorded one serves the platform and another instance requires its contract
- **THEN** apply SHALL exit 2, name the contract and the instance, and write nothing

### Requirement: The provider's own instance counts for what it still requires

The applied instance SHALL count as losing a contract only when both its recorded `status.requiredContracts` and its new render hold the contract.

#### Scenario: The provider stops requiring its own contract

- **WHEN** only the applied instance has recorded the lost contract and its new render no longer requires it
- **THEN** apply SHALL go on

### Requirement: The provider upgrade gate runs only where a controller recorded a platform

The CLI SHALL skip the gate when the cluster has no `Platform`, its status records no registry, or the cluster has no `TransformerRegistration` CRD. An apply whose render holds no claim and whose recorded inventory holds none SHALL cost no cluster read and no catalog fetch for this gate.

#### Scenario: No controller

- **WHEN** the `Platform` status records no registry
- **THEN** apply SHALL proceed without judging the claim

#### Scenario: No claim in the render

- **WHEN** the render and the recorded inventory hold no `TransformerRegistration`
- **THEN** the gate SHALL read nothing

### Requirement: The provider upgrade gate fails or warns when it cannot judge

When no verdict can be reached (the registry does not answer or refuses the credentials, or the platform cannot be generated or read) and instances would be at risk, the CLI SHALL fail and write nothing; when nothing can be lost, it SHALL warn once and go on. A failed cluster read SHALL fail. When RBAC forbids reading the `Platform`, listing claims, or listing `ModuleInstances` where the answer depends on it, the CLI SHALL warn, name the missing right and go on.

#### Scenario: No verdict and nothing to lose

- **WHEN** the catalog cannot be fetched and the stored claim does not serve the platform, or no instance requires its `provides`
- **THEN** apply SHALL warn that the check could not be made and that the controller checks the registration after the apply, and go on

#### Scenario: Registry does not answer

- **WHEN** instances are at risk and the catalog cannot be fetched because of a transient registry failure
- **THEN** apply SHALL exit 3 and write nothing

#### Scenario: Registry refuses the credentials

- **WHEN** instances are at risk and the registry answers 401 or 403 for the catalog
- **THEN** apply SHALL exit 4, name the registry and `opm registry login <host>`, and write nothing

#### Scenario: Instances cannot be listed

- **WHEN** the claim would be refused and listing `ModuleInstances` is forbidden
- **THEN** apply SHALL warn with the verdict and the missing right, and go on

#### Scenario: Dry run shows the refusal

- **WHEN** `--dry-run` renders a claim that a real apply would refuse
- **THEN** the dry run SHALL exit 2 with the refusal
