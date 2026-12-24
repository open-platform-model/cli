## Why

After a failed apply `status` could read `Ready`, since the refused object is in no record. A record that has a spec and no inventory read as an empty, ready instance. The applied version of a healthy controller-managed instance read as different from the wanted one.

## What Changes

- An instance whose last CLI apply did not finish is `NotReady`.
- An instance is empty and `Ready` only when an inventory was written.
- Versions are compared without the leading `v` and shown with it.

SemVer: PATCH.

## User stories

- As a user, I want `status` to say that my apply did not finish, so that I run it again.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `mod-status`, `inventory-listing`: the unfinished apply, the empty instance and the version form.

## Impact

`internal/workflow/query`, `internal/kubernetes`, `internal/inventory` and `internal/cmd/instance`.
