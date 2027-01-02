# inventory-ownership

## ADDED Requirements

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
