## Purpose

Defines instance ownership semantics derived from the `ModuleInstance` CR's `spec.owner` marker so the CLI and the controller can interoperate without silently taking over each other's instances.

## Requirements

### Requirement: spec.owner defines instance ownership

Instance ownership SHALL be determined from the `ModuleInstance` CR's `spec.owner` field. A CR the CLI writes SHALL always carry `spec.owner: cli` explicitly. For reads: an absent CR or `spec.owner: cli` SHALL resolve to CLI-executor mode; `spec.owner: controller` SHALL resolve to controller-owned. (An absent or empty `spec.owner` on an existing CR means controller-managed by the controller's own defaulting contract; the CLI SHALL treat any value other than `cli` as controller-owned.)

#### Scenario: CLI-owned instance

- **WHEN** the CLI reads a `ModuleInstance` with `spec.owner: cli`
- **THEN** the instance SHALL resolve to CLI-executor mode

#### Scenario: Controller-owned instance

- **WHEN** the CLI reads a `ModuleInstance` with `spec.owner: controller` or without `spec.owner`
- **THEN** the instance SHALL resolve to controller-owned

### Requirement: Ownership is exclusive across tools

The CLI and the controller SHALL treat ownership as exclusive, coordinated through the `ModuleInstance` CR's `spec.owner` field. The CLI MUST NOT act as the resource reconciler (apply, prune, inventory write, status write) for an instance whose `spec.owner` is not `cli`. The controller skips render/apply/prune for `spec.owner: cli` instances (controller-side contract, enhancement 0006 ("Explicit `spec.owner` marker; the operator skips CLI-owned CRs")/A4).

#### Scenario: CLI sees controller-owned instance

- **WHEN** the CLI loads a `ModuleInstance` whose `spec.owner` is `controller`
- **THEN** the CLI SHALL treat the instance as not mutable by the CLI's direct-resource path

#### Scenario: Controller sees CLI-owned instance

- **WHEN** the controller reconciles a `ModuleInstance` with `spec.owner: cli`
- **THEN** the controller SHALL skip render/apply/prune and never touch CLI-written status fields

### Requirement: `opm instance apply` against a controller-owned instance acts as a spec editor only

`opm instance apply` against a controller-owned instance SHALL act as a spec editor only: unify the value inputs, server-side-apply the CLI-owned spec with `spec.module` and `spec.values` updated (field manager `opm-cli`), then wait, bounded, for the controller's reconcile and report its resulting status. In this mode the CLI MUST NOT render-and-apply resources, prune, write `status`, or run the status-RBAC pre-flight. The version-skew ceiling gate still applies.

#### Scenario: Values update on a controller-owned instance

- **WHEN** `opm instance apply` targets an instance with `spec.owner: controller` and new values
- **THEN** the CLI SHALL patch `spec.values`, wait for the controller's reconcile, and report the controller's `Ready` outcome
- **AND** SHALL NOT apply or prune any resource itself

#### Scenario: No status writes in thin-editor mode

- **WHEN** a thin-editor apply completes
- **THEN** the CLI SHALL NOT have written any `status` field on the CR

### Requirement: A module resolving from local bytes is refused in thin-editor mode

A module resolving from local bytes (local directory, or a local-path `replaceWith` in effect) SHALL be refused in this mode: the controller cannot fetch a local checkout. (Requirement: `opm instance apply` against a controller-owned instance acts as a spec editor only)

#### Scenario: Local module refused in thin-editor mode

- **WHEN** the apply's module would resolve from a local directory or local replacement
- **AND** the target instance is controller-owned
- **THEN** the CLI SHALL refuse, naming publish as the remedy

### Requirement: A thin-editor apply carries the live `spec.owner` value and never changes it

The applied document SHALL carry the instance's current `spec.owner` value, read from the live CR, rather than omitting the field. Omitting it does not leave ownership untouched: it releases this field manager's claim, and the API server prunes the controller's ownership marker. The CLI SHALL NOT change the owner's value in this mode. (Requirement: `opm instance apply` against a controller-owned instance acts as a spec editor only)

#### Scenario: The controller's ownership survives a values edit

- **WHEN** a thin-editor apply updates `spec.values` on an instance with `spec.owner: controller`
- **THEN** `spec.owner` SHALL still be `controller` afterwards
- **AND** `spec.module` SHALL be unchanged unless the apply itself changed it

### Requirement: Ownership mode resolution is implemented in exactly one function that all mutating commands consume

The mapping from `spec.owner` to a CLI execution mode SHALL be implemented in exactly one function that all mutating commands (`apply`, `delete`) consume. CLI-executor mode (absent CR or `spec.owner: cli`) drives the direct render/apply/prune/status path; controller-owned mode drives the thin-editor apply and finalizer-delegating delete paths.

#### Scenario: Apply and delete share the resolver

- **WHEN** `apply` and `delete` evaluate ownership for the same CR
- **THEN** both SHALL obtain their mode from the same resolution function

#### Scenario: Modes route to distinct paths

- **WHEN** the resolver reports controller-owned
- **THEN** `apply` SHALL take the thin-editor path and `delete` the finalizer-delegation path, with no resource-level writes from the CLI

### Requirement: The CLI never changes an instance's `spec.owner`

The CLI SHALL NOT change an instance's `spec.owner`: `apply` writes `cli` when it creates an instance and restates the existing value otherwise, so a controller-owned instance is always one created outside the CLI.

#### Scenario: No CLI command changes the owner

- **WHEN** a user looks for a CLI command or flag that moves an instance between CLI and controller ownership
- **THEN** none exists; `spec.owner` is set at creation and changed only outside the CLI

### Requirement: Controller-owned instance delete hands cleanup to the finalizer

`opm instance delete` against a controller-owned instance SHALL delete the `ModuleInstance` CR and delegate workload cleanup to the controller's `opmodel.dev/cleanup` finalizer, waiting bounded and reporting completion.

#### Scenario: Delete of a controller-owned instance

- **WHEN** `opm instance delete` targets a controller-owned instance and the controller is ready
- **THEN** the CLI SHALL delete the CR, wait for finalizer cleanup, and report the removal

### Requirement: `opm instance delete` verifies that the controller is ready before it deletes a controller-owned instance and refuses when it is not

Before deleting, the CLI SHALL verify the controller is ready and refuse when it is not: deleting a finalizer-armed CR with no running controller wedges the CR in terminating state. The readiness check SHALL locate the controller by its fixed names, as the `controller-lifecycle` capability's running-controller check defines. (Requirement: Controller-owned instance delete hands cleanup to the finalizer)

#### Scenario: Delete refused while the controller is down

- **WHEN** the controller Deployment is not available
- **AND** `opm instance delete` targets a controller-owned instance
- **THEN** the CLI SHALL refuse, explaining the finalizer would wedge without a running controller

### Requirement: `opm instance delete` of a controller-owned instance reports the outcome that actually occurred and never claims a prune it has not established

Whether the controller removes the workloads is governed by the answer of the capability `namespace-annotations`. When it is no, the controller removes the CR and deliberately orphans the workloads. The CR's disappearance therefore proves the finalizer completed, not that anything was pruned. The CLI SHALL report the outcome that actually occurred and MUST NOT claim a prune it has not established. (Requirement: Controller-owned instance delete hands cleanup to the finalizer)

#### Scenario: Delete without spec.prune reports the orphaning

- **WHEN** `opm instance delete` removes a controller-owned instance whose `spec.prune` is unset
- **THEN** the CLI SHALL report that the resources were left running, and name the remedy
- **AND** SHALL NOT report that any resource was pruned

#### Scenario: The annotation kept them

- **WHEN** `opm instance delete` removes a controller-owned instance with `spec.prune: true` whose namespace has `opmodel.dev/prune: "false"`
- **THEN** the remedy SHALL be the annotation, and not `spec.prune`

#### Scenario: The resources are gone all the same

- **GIVEN** a delete that was to leave the resources running
- **WHEN** the ModuleInstance is gone and a tracked resource is gone or being deleted
- **THEN** the CLI SHALL say how many are gone or going
- **AND** SHALL NOT say that they were left running

### Requirement: A delete waits for the controller to take the instance over

When a controller-owned instance has `spec.prune`, a non-empty inventory and no `opmodel.dev/cleanup` finalizer, `opm instance delete` SHALL say that it waits and SHALL wait, bounded by `--timeout`, for the finalizer before it deletes the `ModuleInstance`. When the finalizer does not come it SHALL refuse with exit code 2 and change nothing. A dry run SHALL say that the delete would wait.

#### Scenario: The controller never takes over

- **WHEN** the finalizer is still missing when the wait ends
- **THEN** the `ModuleInstance` is kept and the command says that nothing was deleted

#### Scenario: The controller takes over during the wait

- **WHEN** the finalizer appears within the time limit
- **THEN** the command deletes the `ModuleInstance` and waits for the cleanup

### Requirement: The closing line of a controller delete counts only what is gone

After the `ModuleInstance` is gone the CLI SHALL read the tracked resources. It SHALL count as pruned only those that the read does not find, and SHALL list each other one as left, terminating or not checkable.

#### Scenario: A tracked resource is still there

- **WHEN** one tracked resource can still be read after the cleanup
- **THEN** the command does not report it as pruned and lists it

### Requirement: A thin-editor apply refuses what the flags forbid

For a controller-owned instance whose objects the controller deletes, `opm instance apply` and `opm module apply` SHALL, before the spec is written and on a dry run, refuse `--no-prune` with exit code 2 and name what decided, and refuse a render of nothing over a non-empty inventory without `--force`. Every apply flag SHALL be honoured, refused or warned about; `--platform` SHALL draw a warning that the controller renders with the Platform of the cluster.

#### Scenario: No-prune under spec.prune

- **WHEN** `--no-prune` is set and `spec.prune` of the instance is true
- **THEN** the command exits 2 and writes nothing

#### Scenario: Empty render without force

- **WHEN** the values render no object, the inventory is not empty, `spec.prune` is true and `--force` is not set
- **THEN** the command fails and writes nothing

### Requirement: The dry run of a thin-editor apply lists what the controller removes

The dry run SHALL list the tracked resources that the render no longer holds, and say of each whether the controller removes it, keeps it or leaves it behind, by the answer of the capability `namespace-annotations` and `spec.dataPolicy`, and name what decided.

#### Scenario: Dry run with stale resources

- **WHEN** a tracked ConfigMap is not in the render and `spec.prune` is true
- **THEN** the dry run lists it as one the controller would remove

### Requirement: The dry run of a thin-editor apply names marked objects by the version of the controller

With `spec.prune` set, the dry run SHALL read the live objects that the render no longer holds. One that a keeping `opmodel.dev/keep` annotation holds SHALL be listed as kept when the controller knows the mark, as removed when the controller is older, and, when the version cannot be read, as kept only from the version that knows the mark. An object that cannot be read SHALL be listed as without a mark, and SHALL NOT fail the dry run.

#### Scenario: A marked object leaves the render

- **WHEN** a tracked, marked Secret is not in the render, `spec.prune` is true and the controller knows the mark
- **THEN** the dry run lists it as kept, with the mark as the reason, and does not count it as one the controller would remove

#### Scenario: The controller is older than the mark

- **WHEN** the same dry run finds the controller `1.6.0`
- **THEN** the Secret is listed as one the controller would remove, and a warning says that this controller does not know the mark

#### Scenario: A marked claim with the data policy Delete

- **WHEN** a tracked, marked PersistentVolumeClaim is not in the render, `spec.dataPolicy` is `Delete` and the controller knows the mark
- **THEN** it is listed as kept

### Requirement: A thin-editor apply reports the wrong keep values of the module

An apply of a controller-managed instance, and its dry run, SHALL warn once for each rendered object whose `opmodel.dev/keep` annotation has a value other than `true` and `false`. It SHALL NOT read the live objects for it: the controller reports a value that was set by hand. The warning SHALL say what the controller in the cluster does with such an object, and SHALL NOT stop the apply.

#### Scenario: The module sets a wrong value

- **WHEN** a rendered Secret of a controller-managed instance carries `opmodel.dev/keep: "ture"`
- **THEN** the apply and its dry run warn with the object and the value, and the spec is written as without it
