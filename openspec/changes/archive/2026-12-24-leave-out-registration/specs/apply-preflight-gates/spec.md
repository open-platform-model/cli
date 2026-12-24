# Spec Delta

## REMOVED Requirements

### Requirement: A provider upgrade that would strand instances is refused before the first write

**Reason**: A CLI apply no longer applies a registration, so there is nothing to judge.

**Migration**: Capability `provider-registration`. The controller checks a registration that it applies.

### Requirement: An unchanged claim is not judged

**Reason**: A CLI apply no longer applies a registration, so there is nothing to judge.

**Migration**: Capability `provider-registration`. The controller checks a registration that it applies.

### Requirement: A claim that drops a required contract is refused

**Reason**: A CLI apply no longer applies a registration, so there is nothing to judge.

**Migration**: Capability `provider-registration`. The controller checks a registration that it applies.

### Requirement: A render that drops a recorded claim is refused

**Reason**: A CLI apply no longer applies a registration, so there is nothing to judge.

**Migration**: Capability `provider-registration`. The controller checks a registration that it applies.

### Requirement: The provider's own instance counts for what it still requires

**Reason**: A CLI apply no longer applies a registration, so there is nothing to judge.

**Migration**: Capability `provider-registration`. The controller checks a registration that it applies.

### Requirement: The provider upgrade gate runs only where a controller recorded a platform

**Reason**: A CLI apply no longer applies a registration, so there is nothing to judge.

**Migration**: Capability `provider-registration`. The controller checks a registration that it applies.

### Requirement: The provider upgrade gate fails or warns when it cannot judge

**Reason**: A CLI apply no longer applies a registration, so there is nothing to judge.

**Migration**: Capability `provider-registration`. The controller checks a registration that it applies.

## MODIFIED Requirements

### Requirement: The gates run in a fixed order, all before the first resource write

The gates SHALL run in the order: CRD presence, CRD field floor, controller-version ceiling (skipped only for the controller's own instance during `opm controller install`), ownership resolution, status-RBAC pre-flight, the ownership guard over every rendered resource (capability `apply-pruning`), the serving registration check (capability `provider-registration`) for a render or a record that holds a `TransformerRegistration`, all before the first resource write.

#### Scenario: Gates precede all writes

- **WHEN** any gate fails during `opm instance apply`
- **THEN** zero resources SHALL have been created or modified in the cluster

### Requirement: Dry-run applies skip four gates and still resolve ownership and run the ownership guard

Dry-run applies SHALL skip the CRD presence, CRD field floor, controller-version ceiling and status-RBAC gates (they write nothing those gates protect). A dry run SHALL still resolve ownership and SHALL still run the ownership guard, so that it previews the refusal of the real run (capability `apply-pruning`). It SHALL also run the serving registration check.

#### Scenario: Dry-run skips gates

- **WHEN** `opm instance apply --dry-run` runs against a cluster without the ModuleInstance CRD
- **THEN** the render SHALL be produced without the missing-CRD error

#### Scenario: Dry-run runs the ownership guard

- **WHEN** `opm instance apply --dry-run` runs and a rendered resource exists without an OPM managed-by label
- **THEN** the dry run SHALL report the refusal of the ownership guard and SHALL exit 1
