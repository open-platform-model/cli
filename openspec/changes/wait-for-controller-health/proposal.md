# Proposal

## Why

`opm instance apply --wait` says that an app works when it does not. For an instance that the controller manages, the flag is accepted and does nothing: the command ends well as soon as the controller has handed the objects to Kubernetes. A script that switches visitors over after such an apply sends them to pods that never start. The controller knows better: it reports `Healthy` on the instance, and no command waits for it.

## What Changes

- With `--wait`, an apply of a controller-managed instance waits until the controller reports it healthy for the version just applied. Otherwise it fails and names the objects that are not healthy.
- When the apply changes nothing, the command asks the controller to look again and counts only the answer to that. The last report can be half an hour old.
- Shortly before the time is over it asks once more, because the controller looks less and less often after an apply.
- An apply, with and without `--wait`, no longer takes "still at work" of the controller for a failure.
- Ctrl-C during that wait ends the command with exit code 1 and says that the change is written.

Without `--wait` nothing changes. Instances that the CLI manages are not touched by this change.

SemVer: MINOR. No command, flag or exit code is new. A script that passed `--wait` for a controller-managed instance and always succeeded can now fail, which is the purpose.

## User stories

- As an operator with a release script, I want `--wait` to fail when the new version does not run, so that the script stops before the visitors are switched over.
- As an operator, I want the error to name the objects, so that I know where to look.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `inventory-ownership`: the apply of a controller-managed instance with `--wait` waits for its health.
- `mod-apply`: what `--wait` and `--timeout` cover.

## Impact

`internal/inventory`, `internal/workflow/apply`, and the help of `opm instance apply` and `opm module apply`. One new right is not needed: the command already patches the `ModuleInstance`.
