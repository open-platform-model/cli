## Why

On an instance the controller wrote before, the digests left out of an unfinished record stayed, so it looked finished. A failed status write was retried with one identity less.

## What Changes

- The record of an unfinished apply writes the three digests empty.
- The CRD schema, not a failed write, decides whether both identities are recorded.

SemVer: PATCH.

## User stories

- As a user, I want an unfinished apply to show as unfinished also after a hand-over, so that I run it again.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `apply-pruning`: the record of an unfinished apply and the identities.

## Impact

`internal/workflow/apply` and `internal/inventory`.
