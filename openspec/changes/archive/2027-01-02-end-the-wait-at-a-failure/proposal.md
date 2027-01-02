# Proposal

## Why

When a one-time task of a new version fails, `--wait` still waits until its time is over, five minutes unless set, although Kubernetes has said at once that the task will not succeed. And where a policy of the cluster rewrote a task when it was made, such as its image, a second apply of the same version leaves the task as it is and does not look at it: beside a failed task, the command says that the instance is healthy.

## What Changes

- A wait with `--wait` ends at once when Kubernetes reports that an object has failed: a Job that ended in failure, or a Deployment past its progress deadline. The error names the object and the reason. It holds for instances of the CLI and of the controller.
- A rollout that was stuck already before the apply does not end the wait. Its cause may be repaired by then, and Kubernetes takes the report back only when the app is available.
- For an instance of the CLI, the wait also covers an unchanged one-time task that the cluster refuses to update. Every other unchanged task is waited for already. A task that finished and was cleaned up is still not waited for.

- The wait for an instance of the CLI ends well only when all its objects are healthy at one look, and it ends when another version is applied meanwhile.
- The error at a failed task says how the task runs again.
- `opm instance status` and the wait show a custom resource as not ready while its status is about an earlier generation, and judge a kind of another project by its own `Ready` condition. That comes with the library.

Everything else that is not healthy still means "not yet".

SemVer: MINOR. No command, flag or exit code is new. A script can fail where the failure of such a rewritten task was not seen before.

## User stories

- As an operator with a release script, I want to hear of a failed migration at once, so that I do not wait five minutes for it.
- As an operator, I want `--wait` not to call an app healthy whose task has failed, so that I can rely on it.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `mod-apply`: the wait for a CLI-managed instance.
- `inventory-ownership`: the wait for a controller-owned instance.
- `mod-status`: the health of custom resources.

## Impact

`internal/kubernetes`, `internal/inventory`, `internal/workflow/apply`. Commands: `opm instance apply`, `opm module apply` and, for the health of custom resources, `opm instance status`. The library pin moves to a version with `health.Failed`.
