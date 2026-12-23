## Why

`opm controller uninstall --remove-finalizers` removed the cleanup finalizers while the controller still ran. The controller put them back, and after the uninstall nothing was left to remove them, so a later delete of the instance hung (open-platform-model/cli issue 377).

## What Changes

- With `--remove-finalizers`, uninstall deletes the controller Deployment first, waits until the Deployment and its pods are gone, and only then removes the finalizers.
- A new `--timeout` flag (default 5m) bounds that wait. On a timeout no instance is changed and the command can be run again.
- A controller Deployment that is already gone is not an error.
- Without the flag, uninstall behaves as before.

SemVer: PATCH.

## User stories

- As a cluster admin, I want the finalizers to stay removed after an uninstall, so that I can delete my apps later.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `controller-lifecycle`: the order of uninstall with `--remove-finalizers`.

## Impact

`opm controller uninstall` (`internal/controller`, `internal/cmd/controller`), `README.md`.
