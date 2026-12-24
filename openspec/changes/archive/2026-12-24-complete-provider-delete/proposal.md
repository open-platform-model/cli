## Why

A delete of a provider could lose its registration step with no word: a denied read was silent, a failed delete only warned, and the finalizer was removed on a check made before the confirmation.

## What Changes

- A denied read of a registration that nothing records is said.
- A failed removal of a registration stops the delete and keeps the record, except a denial on an unrecorded one.
- The users are read again before the finalizer is removed, and the delete verdict judges the registration.

SemVer: PATCH.

## User stories

- As a platform operator, I want a delete that could not check or finish to say so, so that no app loses its provider unseen.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `provider-registration`: the delete of a provider.

## Impact

`internal/workflow/apply` and `internal/cmd/instance`.
