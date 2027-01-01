# Proposal

## Why

When a one-time task of a new version fails, `--wait` still waits until its time is over, five minutes unless set, although Kubernetes has said at once that the task will not succeed. And for an instance that the CLI manages, a failed task that the apply left as it was is not looked at at all: the command says that the instance is healthy.

## What Changes

- A wait with `--wait` ends at once when Kubernetes reports that an object has failed: a Job that ended in failure, or a Deployment past its progress deadline. The error names the object and the reason. It holds for instances of the CLI and of the controller.
- For an instance of the CLI, the wait also covers a one-time task that the apply left unchanged. A task that finished and was cleaned up is still not waited for.

Everything else that is not healthy still means "not yet".

SemVer: MINOR. No command, flag or exit code is new. A script can fail where a failed task was not seen before.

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

## Impact

`internal/kubernetes`, `internal/inventory`, `internal/workflow/apply`. Commands: `opm instance apply` and `opm module apply`. The library pin moves to a version with `health.Failed`.
