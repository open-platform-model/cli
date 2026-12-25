## Why

The record rounded large whole numbers, forgot a kept object after a second change of identity, and a server-side apply alone left removed Secret keys behind, reset the replica count and ran a cleaned-up task again.

## What Changes

- Values are recorded exactly; a number that cannot be kept is refused.
- A kept object gets the new identity of its instance.
- An apply removes the dropped Secret keys, hands the replica count over, takes over fields the controller applied, and does not run a finished, cleaned-up task again.
- The library moves to 1.4.0.

SemVer: MINOR.

## User stories

- As a user, I want the record and the cluster to hold what my module says.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `instance-inventory`: exact values, and the identity of kept objects.
- `apply-pruning`: what an apply does beside the server-side apply.

## Impact

`internal/kubernetes`, `internal/workflow`, `internal/inventory`, `internal/cmd/instance`, `go.mod`.
