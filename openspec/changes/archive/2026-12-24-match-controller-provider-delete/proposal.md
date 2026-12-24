## Why

The controller holds the delete of a provider in use whatever `spec.prune` says, and does not count an instance that is being deleted. The CLI differed in both. A user that appeared after the first check lost the provider although the finalizer stayed.

## What Changes

- A controller-managed provider in use is refused also without `spec.prune`.
- An instance that is being deleted does not count as a user.
- The users are read again before the registration is deleted.

SemVer: PATCH.

## User stories

- As a platform operator, I want the CLI and the controller to refuse the same deletes, so that neither surprises me.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `provider-registration`: which delete is refused.

## Impact

`internal/workflow/apply` and `internal/cmd/instance`.
