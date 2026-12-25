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

### Requirement: A user who may not read CustomResourceDefinitions passes the CRD gates from the OpenAPI document

When reading the `moduleinstances.opmodel.dev` CustomResourceDefinition is forbidden, the CRD-presence and field-floor gates SHALL be judged from the OpenAPI document of the API server, which every signed-in user can read. When that document cannot be read either, the gates SHALL be skipped with a debug line. A gate read that the API server denies SHALL exit 4.

#### Scenario: Namespace user applies

- **WHEN** a user who may not read CustomResourceDefinitions runs `opm instance apply` against a current CRD
- **THEN** the apply SHALL proceed

#### Scenario: Namespace user sees the missing CRD

- **WHEN** reading the CustomResourceDefinition is forbidden and the API server does not serve `opmodel.dev/v1alpha1`
- **THEN** apply SHALL fail with the install hint before any resource is applied

### Requirement: Every object is asked about before the first write

Before the first write of a real apply, `opm instance apply` and `opm module apply` SHALL send every object as a server-side dry run with the field manager and force of the apply. When the API server refuses one, the command SHALL write nothing, name each refused object with its reason and remedy, and exit 1.

#### Scenario: One object is refused

- **WHEN** the dry run of one of three objects is refused
- **THEN** no object and no record is written

### Requirement: An object that cannot be judged alone does not stop the apply

The apply SHALL go on when the dry run can give no verdict: for a custom resource whose definition the same apply creates or changes, and for an object in a namespace the same apply creates or changes.

#### Scenario: A custom resource comes with its definition

- **WHEN** the apply creates a definition and a resource of it
- **THEN** the resource is not asked about and the apply goes on

#### Scenario: No verdict from the cluster

- **WHEN** the kind is not served, a webhook does not support dry run, the caller may not patch the object, or the answer names a missing thing that the same apply may create
- **THEN** the apply goes on

#### Scenario: A denial that an earlier object may cure

- **WHEN** an admission policy denies the dry run of an object that does not exist yet
- **THEN** the apply goes on, while a validation error of such an object stops it

### Requirement: A refused selector change names the label

When the API server refuses a change of `spec.selector` and the selector differs from the live one because of the labels, the command SHALL name the added, changed or removed labels.

#### Scenario: A label was added

- **WHEN** the rendered selector holds a label the live one does not
- **THEN** the message names that label

### Requirement: A finished one-time task that changed is replaced

When the dry run of the instance's own finished batch/v1 Job is refused only for fields that cannot change, the apply SHALL delete the Job with its pods, wait until it is gone, create the new one and print a line `replaced`. A Job that has not finished SHALL NOT be touched: the apply SHALL stop before the first write and say that the task still runs and what to do.

#### Scenario: Finished task

- **WHEN** a Job of the instance with the condition Complete or Failed changed its pod template, and it carries no adopt annotation
- **THEN** it is deleted with a UID and resourceVersion precondition and created again, and the command says so

#### Scenario: Dry run

- **WHEN** `--dry-run` or `instance diff` meets such a task
- **THEN** it says `would replace`

#### Scenario: Running task

- **WHEN** the changed Job has no Complete or Failed condition
- **THEN** nothing is deleted or written, and the command says that the task still runs

#### Scenario: Unchanged task

- **WHEN** the API server accepts the dry run of a Job
- **THEN** the Job is not replaced

### Requirement: A missing service account is named

`opm instance apply` and `opm module apply` SHALL warn once for each service account that a rendered pod asks for, that is not `default`, is not rendered and is not in the namespace. The warning SHALL NOT fail the command. When the account cannot be read, there SHALL be no warning.

#### Scenario: An account nothing creates

- **WHEN** a workload names a service account that neither the module nor the cluster holds
- **THEN** the apply warns and goes on

### Requirement: A check without an answer stops the apply

When a dry run before the first write gets no response, a server error of an app that brings no webhook, too many requests or credentials that are not accepted, `opm instance apply` and `opm module apply` SHALL write and remove nothing, say to try again, and exit with the code of the cause.

#### Scenario: A failing admission webhook

- **WHEN** the dry run of one object answers with a server error
- **THEN** nothing is written, no Job is deleted and the command exits non-zero

#### Scenario: The app brings the webhook

- **WHEN** the render holds a webhook configuration, a CustomResourceDefinition with a conversion webhook or an APIService, and a dry run answers with a server error
- **THEN** the apply goes on, and each removal waits for the turn of its own object

### Requirement: A Job is replaced only when the new one can follow

Before it deletes a finished Job, the apply SHALL ask the API server by a dry run under another name whether it would create the new one, and SHALL keep the old Job when the server refuses or gives no answer. It SHALL delete the old Job in its own turn, directly before it creates the new one. A Job that the server stored although the answer was lost SHALL be recorded as applied.

#### Scenario: A policy that refuses the new task

- **WHEN** the server would not create the new Job
- **THEN** the old Job stays and nothing is written
