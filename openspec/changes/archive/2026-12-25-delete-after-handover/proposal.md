## Why

A delete right after a change of owner could read the list of objects while the controller was still applying, so it said `deleted` and objects stayed.

## What Changes

- `instance delete` of a CLI-owned instance waits until the controller has acknowledged the change of owner, then reads the list.
- Without a controller it does not wait. For an instance the controller took over and never acknowledged it deletes nothing.

SemVer: PATCH.

## User stories

- As a user, I want `deleted` to mean that the objects are gone.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `inst-commands`: the wait of delete.

## Impact

`internal/inventory`, `internal/cmd/instance`.
