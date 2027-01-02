# mod-apply

## ADDED Requirements

### Requirement: The wait for the applied resources ends at once at a failure

With `--wait`, `opm instance apply` and `opm module apply` of a CLI-managed instance SHALL exit 1 as soon as a resource has failed by the library's `health.Failed`: a Job that ended in failure, or a Deployment past its progress deadline. The error SHALL name every resource that has failed by then, each with its reason (`JobFailed` or `ProgressDeadlineExceeded`).

#### Scenario: A task fails

- **WHEN** an applied Job gets the condition `Failed=True` while another resource is not healthy yet
- **THEN** the command exits 1 at the next look, names the Job and `JobFailed`, and does not wait for `--timeout`

#### Scenario: A rollout is stuck

- **WHEN** an applied Deployment that observed its generation reports `Progressing=False` with reason `ProgressDeadlineExceeded`, and an earlier look of this wait found it without that report
- **THEN** the command exits 1 at the next look and names the Deployment and `ProgressDeadlineExceeded`

### Requirement: A rollout that was stuck before the apply does not end the wait

`ProgressDeadlineExceeded` SHALL end the wait for a CLI-managed instance only when an earlier look of the same wait found the Deployment without that report. A report that is still about an earlier generation counts as the report, not as its absence. Until then the Deployment SHALL count as not ready yet. A failed Job SHALL end the wait at the first look too.

#### Scenario: A stuck rollout that gets healthy

- **WHEN** a Deployment reports `ProgressDeadlineExceeded` from the first look on, and becomes healthy before `--timeout` is over
- **THEN** the command exits 0

#### Scenario: A stuck rollout that stays so

- **WHEN** a Deployment reports `ProgressDeadlineExceeded` at every look
- **THEN** the command exits 1 when `--timeout` is over and names the Deployment

#### Scenario: Only the number of pods changes

- **WHEN** the report is there before the apply, the apply changes only the replicas, and the report is first about the earlier generation and then about the new one
- **THEN** the command goes on waiting

#### Scenario: A rollout that gets stuck again

- **WHEN** the report of the first look goes away and comes back later
- **THEN** the command exits 1 at that look and names the Deployment

#### Scenario: A task that had failed before

- **WHEN** the first look finds a Job with the condition `Failed=True`
- **THEN** the command exits 1 at once

### Requirement: Only a failure ends the wait early

With `--wait`, a resource that is not healthy and has not failed by `health.Failed` SHALL keep the wait going. No other wait of the CLI, such as the one for a CustomResourceDefinition or for a deleted resource, SHALL end because a resource has failed.

#### Scenario: The report is about the version before

- **WHEN** a Deployment reports `ProgressDeadlineExceeded` and has not observed the generation of this apply yet
- **THEN** the command goes on waiting

#### Scenario: A pod that crashes again and again

- **WHEN** a pod of an applied Deployment restarts, and Kubernetes does not report the Deployment as stuck
- **THEN** the command goes on waiting

#### Scenario: A failed task is deleted

- **WHEN** `opm instance delete --wait` waits for a failed Job to disappear
- **THEN** the wait goes on until the Job is gone

### Requirement: The wait covers a task that the apply left unchanged

With `--wait`, an apply of a CLI-managed instance SHALL also wait for a one-time task that did not change, also when it left the task as it is because the API server refuses to update it. It SHALL NOT wait for a task that finished and that the cluster has cleaned up.

#### Scenario: An unchanged task has failed

- **WHEN** the same version is applied again with `--wait`, a policy of the cluster rewrote the image of its Job, and the Job has failed
- **THEN** the command exits 1 and names the Job

#### Scenario: An unchanged task has succeeded

- **WHEN** the same version is applied again with `--wait` and its Job has completed
- **THEN** the command exits 0

#### Scenario: A task that was cleaned up

- **WHEN** the same version is applied again with `--wait` and its Job finished and is gone because of its time to live
- **THEN** the command does not wait for the Job

### Requirement: The wait ends well only when all resources are healthy at one look

With `--wait`, an apply of a CLI-managed instance SHALL exit 0 only after a look at which every resource of the version was healthy. A resource that was healthy at an earlier look SHALL be read again, except a Job that has completed, which counts as healthy from then on.

#### Scenario: An app breaks while another resource is not ready yet

- **WHEN** a Deployment was healthy, its pod crashes for good, and a Job of the same version completes after that
- **THEN** the command goes on waiting, and exits 1 when `--timeout` is over and names the Deployment

#### Scenario: A completed task is cleaned up during the wait

- **WHEN** a look finds a Job completed, and the cluster deletes it because of its time to live before the other resources are healthy
- **THEN** the command does not miss it, and exits 0 when the others are healthy

### Requirement: The wait ends when another version is applied meanwhile

With `--wait`, an apply of a CLI-managed instance SHALL exit 1 and say that the instance was changed while it waited, when the `ModuleInstance` no longer records the render of this apply or is no longer managed by the CLI. It SHALL exit 1 too when the `ModuleInstance` is gone or is being deleted. A failed read of it SHALL NOT end the wait, and the command SHALL NOT exit 0 without an answer. An end for these reasons SHALL say that the health is not known, and not that the instance is not healthy.

#### Scenario: Somebody else applies another version

- **WHEN** a second apply records another version while the first one waits, and that version is healthy
- **THEN** the first command exits 1 and does not report the health of the other version

#### Scenario: Somebody else applies the same version

- **WHEN** a second apply records the same render
- **THEN** the first command goes on waiting

### Requirement: The error names how a failed task runs again

An apply leaves a failed Job that did not change as it is. When a failed Job ends the wait, the error SHALL say that the task has to be deleted before the same version runs it again, and SHALL give the command.

#### Scenario: A task has failed

- **WHEN** the Job `migrate` ends the wait
- **THEN** the error holds `kubectl delete job migrate -n <namespace>`

### Requirement: The error does not advise to delete a task that the cluster cleans up

An apply takes a Job that sets `ttlSecondsAfterFinished` and is gone as finished. When such a Job ends the wait, the error SHALL NOT advise to delete it, and SHALL say that it runs again only when its spec changes.

#### Scenario: A failed task with a time to live

- **WHEN** the Job `migrate` sets `ttlSecondsAfterFinished` and ends the wait
- **THEN** the error names it, holds no `kubectl delete`, and says to change its spec
