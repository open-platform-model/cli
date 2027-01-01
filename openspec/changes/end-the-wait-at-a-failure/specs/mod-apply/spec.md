# mod-apply

## ADDED Requirements

### Requirement: The wait for the applied resources ends at once at a failure

With `--wait`, `opm instance apply` and `opm module apply` of a CLI-managed instance SHALL exit 1 as soon as a resource has failed by the library's `health.Failed`: a Job that ended in failure, or a Deployment past its progress deadline. The error SHALL name every resource that has failed by then, each with its reason (`JobFailed` or `ProgressDeadlineExceeded`).

#### Scenario: A task fails

- **WHEN** an applied Job gets the condition `Failed=True` while another resource is not healthy yet
- **THEN** the command exits 1 at the next look, names the Job and `JobFailed`, and does not wait for `--timeout`

#### Scenario: A rollout is stuck

- **WHEN** an applied Deployment that observed its generation reports `Progressing=False` with reason `ProgressDeadlineExceeded`
- **THEN** the command exits 1 at the next look and names the Deployment and `ProgressDeadlineExceeded`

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
