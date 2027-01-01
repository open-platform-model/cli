# inventory-ownership

## ADDED Requirements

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
