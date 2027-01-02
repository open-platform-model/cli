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

### Requirement: With --wait an apply of a controller-owned instance waits until the controller reports it healthy

With `--wait`, `opm instance apply` and `opm module apply` against a controller-owned instance SHALL, after the spec is written, succeed only when the instance reports, for the generation that was written, `Ready` with status `True` and `Healthy` with status `True`. Any other report SHALL keep the wait going until `--timeout` is over, which covers the reconcile and the health together.

#### Scenario: The app gets healthy

- **WHEN** the controller reports `Ready=True` and `Healthy=False` with reason `NotRolledOut` for the written generation, and later `Healthy=True`
- **THEN** the command waits until then, says that the instance is healthy and exits 0

#### Scenario: A healthy report about an earlier version

- **WHEN** `Healthy=True` is reported for a generation before the written one
- **THEN** the command goes on waiting

#### Scenario: The app does not get healthy

- **WHEN** `--timeout` is over and `Healthy` is `False`
- **THEN** the command exits 1, and the error holds the message of `Healthy`, which names the objects, and a next command

#### Scenario: The reconcile waits for its turn

- **WHEN** `Ready` is `Unknown` for the written generation, because the controller waits for a render
- **THEN** the command goes on waiting

### Requirement: A ready instance that tracks no object counts as healthy

In the wait of `--wait`, a controller-owned instance that is `Ready` and tracks no object, for which the controller reports `Healthy` as `Unknown`, SHALL count as healthy.

#### Scenario: An instance without objects

- **WHEN** the instance is `Ready`, tracks no object, and `Healthy` is `Unknown`
- **THEN** the command exits 0

### Requirement: The wait reads the instance only, and nothing changes without --wait

The wait of `--wait` against a controller-owned instance SHALL read the `ModuleInstance` only, never the objects of the instance. Without `--wait`, the output, the exit code and the requests of the command SHALL be as before, except for a controller that is still at work.

#### Scenario: Without the flag

- **WHEN** the same apply runs without `--wait` and the controller reports `Ready=True` and `Healthy=False`
- **THEN** the command exits 0 as soon as `Ready` is reported, and sends no request that it did not send before

### Requirement: The wait for a controller-owned instance ends when no answer can come any more

The wait of `--wait` against a controller-owned instance SHALL end at once with exit code 1 and the reason when `Ready` is `False` for the written generation before it was `True`, when the instance is gone or is being deleted, and when its spec changed after the write, because the report would then be about another version.

#### Scenario: The reconcile fails

- **WHEN** the controller reports `Ready=False` with reason `ApplyFailed` for the written generation
- **THEN** the command exits 1 at once with that reason

#### Scenario: Somebody else changes the instance during the wait

- **WHEN** the generation of the instance becomes higher than the written one
- **THEN** the command exits 1, says that the instance was changed while it waited, and does not report the health of the newer version

#### Scenario: The instance is deleted during the wait

- **WHEN** the instance is gone, or carries a deletion timestamp
- **THEN** the command exits 1 and says so

### Requirement: An apply of a controller-owned instance goes on while the controller is at work

An apply of a controller-owned instance, with or without `--wait`, SHALL NOT take `Ready=Unknown` for an answer, because the controller reports it while it works, until `--timeout` is over. `Ready=Unknown` with reason `ManagedExternally` SHALL end it at once with exit code 1, because the controller then does nothing more with the instance.

#### Scenario: The controller has begun and not finished

- **WHEN** the controller reports `Ready=Unknown` with reason `Progressing` for the written generation, and `Ready=True` a moment later
- **THEN** the command does not exit at the first report, and an apply without `--wait` exits 0 at the second

#### Scenario: The controller does not finish in time

- **WHEN** the report is still `Progressing` when `--timeout` is over
- **THEN** the command exits 1 and says that the time is over

#### Scenario: The controller let the instance go

- **WHEN** the controller reports `Ready=Unknown` with reason `ManagedExternally` for the written generation
- **THEN** the command exits 1 at once

### Requirement: A suspended instance ends the wait at once

The controller does not reconcile a suspended instance and answers no request for it. When `Ready` is `False` with reason `Suspended` for the written generation, the wait of `--wait` SHALL end at once with exit code 1, also when the apply changed nothing, and SHALL say that the instance is suspended and give the message of the controller.

#### Scenario: An unchanged suspended instance

- **WHEN** an apply with `--wait` changes nothing and the instance reports `Ready=False` with reason `Suspended`
- **THEN** the command exits 1 at the first look, names the suspension, and sends no request to look again

### Requirement: A suspended instance is named with the command that resumes it

When the controller reports the instance as suspended, an apply with and without `--wait` SHALL give the command for what suspends it: `kubectl annotate namespace <namespace> opmodel.dev/suspend-` when the annotation of the namespace does, the patch of `spec.suspend` when that is `true`, and both when both do. When the namespace cannot be read, the message of the controller alone SHALL say where.

#### Scenario: The namespace gets suspended while the command waits

- **WHEN** somebody suspends the namespace during the wait
- **THEN** the command exits 1 at the next look, with the message of the controller and the command that takes the annotation off

#### Scenario: The namespace cannot be read

- **WHEN** `spec.suspend` is not `true` and the user may not read the namespace
- **THEN** the error holds the message of the controller and no command to resume the instance

### Requirement: An old report of a suspended namespace does not end the wait

When the instance is reported as suspended, its `spec.suspend` is not `true`, and its namespace can be read and does not suspend, the report is older than the change of the namespace. An apply with and without `--wait` SHALL then go on waiting for the next report, until the time is over.

#### Scenario: An apply right after the annotation is taken off

- **WHEN** the annotation was just removed and the instance still reports reason `Suspended` for the written generation
- **THEN** the command waits for the next report of the controller and judges that one

### Requirement: A failed read does not decide the wait for a controller-owned instance

A failed read of the instance SHALL NOT end the wait and SHALL NOT count as an instance that is gone: the next look decides. When the time is over and the last read had failed, the error SHALL hold that failure. When the instance could not be read even once, the exit code SHALL be the one of that failure.

#### Scenario: A read fails once

- **WHEN** one read of the instance fails and the next one shows `Healthy=True`
- **THEN** the command exits 0

#### Scenario: The right to read is taken away

- **WHEN** every read after the first one is forbidden until the time is over
- **THEN** the command exits 1, and the error holds the refusal

### Requirement: An apply that changes nothing asks the controller to look again

When an apply with `--wait` leaves the generation of a controller-owned instance as it was, the command SHALL set the annotation `opmodel.dev/reconcile-requested-at` of the instance to a new value, SHALL say that it asked the controller to look again, and SHALL count only conditions that the instance reports after `status.lastHandledReconcileAt` changed.

#### Scenario: An app that broke since the last look

- **WHEN** an apply changes nothing, `Healthy=True` stands from an earlier look, and the look that answers the request reports `Healthy=False`
- **THEN** the command does not end well on the earlier report

#### Scenario: The apply changed the spec

- **WHEN** the generation is higher after the write
- **THEN** no request is sent at the start of the wait

#### Scenario: Two commands ask at the same time

- **WHEN** another command replaces the annotation before the controller answers
- **THEN** the answer to that request counts too

### Requirement: A request to look again that is not answered never ends well

When the response to the request to look again is lost, the command SHALL send it again. When the cluster refuses the request, the command SHALL exit 1 and SHALL NOT report the instance as healthy. When the controller does not answer it within `--timeout`, the error SHALL say so and name controller 1.1.0 as the first version that does.

#### Scenario: The request is refused

- **WHEN** the cluster denies the change of the annotation
- **THEN** the command exits 1, and says that the spec is written and the health is not known

#### Scenario: The controller does not know the request

- **WHEN** `Healthy=True` stands from an earlier look and `status.lastHandledReconcileAt` never changes
- **THEN** the command exits 1 when the time is over, and names controller 1.1.0

### Requirement: The wait asks for a last look before its time is over

While a controller-owned instance is not healthy, the command SHALL ask the controller once, in the same way, when 30 seconds of `--timeout` are left, or a quarter of it when that is less. A failure of this request SHALL change nothing in the outcome.

#### Scenario: Healthy since the last look of the controller

- **WHEN** the app got healthy after the last look of the controller, and the next one would come after `--timeout`
- **THEN** the controller looks because of the request, and the command exits 0

### Requirement: An interrupt during the wait for a controller-owned instance is said

After SIGINT or SIGTERM during the wait of `--wait` against a controller-owned instance, the command SHALL say that the change is written and that the controller goes on, and SHALL exit 1. Without `--wait` a signal SHALL end the command as before.

#### Scenario: Ctrl-C during the wait

- **WHEN** the command gets SIGINT while it waits for the health
- **THEN** it exits 1 and says that the spec is written and the controller goes on with it

### Requirement: The wait for a controller-owned instance ends at once at a reported failure

With `--wait`, an apply of a controller-owned instance SHALL exit 1 as soon as the instance reports `Healthy=False` with reason `JobFailed`, or a new report with reason `ProgressDeadlineExceeded`, for the written generation. The error SHALL hold the reason and the message of the condition, which names the objects. Every other reason SHALL keep the wait going. When the apply changed nothing, only a report that answers the request to look again SHALL count.

#### Scenario: A task fails

- **WHEN** the controller reports `Healthy=False` with reason `JobFailed` for the written generation
- **THEN** the command exits 1 at the next look with that reason and the objects

#### Scenario: A failure of the version before

- **WHEN** `Healthy=False` with reason `ProgressDeadlineExceeded` is reported for a generation before the written one
- **THEN** the command goes on waiting

#### Scenario: A rollout is stuck

- **WHEN** the instance reported `NotRolledOut` for the written generation for a minute, and then reports `ProgressDeadlineExceeded`
- **THEN** the command exits 1 at the next look with that reason and the objects

#### Scenario: A controller that does not know the reason

- **WHEN** a Job has failed and the controller reports `NotRolledOut`
- **THEN** the command goes on waiting, and exits 1 with the message of the condition when `--timeout` is over

### Requirement: An old report of a stuck rollout does not end the wait for the controller

`ProgressDeadlineExceeded` SHALL end the wait for a controller-owned instance only when the instance was reported without it for 20 seconds in a row before, after the written generation was reconciled. A report of `Healthy=Unknown` SHALL NOT count as such a time. Until then the wait SHALL go on. `JobFailed` SHALL end the wait at the first look too.

#### Scenario: A stuck rollout that gets healthy

- **WHEN** the instance reports `ProgressDeadlineExceeded` for the written generation from the first look on, and then `Healthy=True`
- **THEN** the command exits 0

#### Scenario: A stuck rollout that stays so

- **WHEN** the instance reports `ProgressDeadlineExceeded` at every look
- **THEN** the command exits 1 when `--timeout` is over, with the message of the condition

#### Scenario: The controller looked before Kubernetes did

- **WHEN** only the replicas changed, and the instance reports `NotRolledOut` for 10 seconds and then `ProgressDeadlineExceeded`
- **THEN** the command goes on waiting

### Requirement: The error of a controller-owned instance names how a failed task runs again

When `JobFailed` ends the wait for a controller-owned instance, the error SHALL say how a failed task runs again, as for a CLI-owned instance: by the command that deletes it, or by a change of a task that sets `ttlSecondsAfterFinished`. It SHALL NOT say that the controller goes on with the task.

#### Scenario: A task has failed under the controller

- **WHEN** the instance reports `Healthy=False` with reason `JobFailed`
- **THEN** the error holds `kubectl delete job` with the namespace, and the name when the version has one task
