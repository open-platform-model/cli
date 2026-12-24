# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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
