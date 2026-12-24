## Why

The record of a failed apply and of `--no-prune` could claim an object that another tool or instance has taken over, and after a change of identity `delete` left behind what the failed apply had relabelled. Some lines of an apply advised a delete that destroys data.

## What Changes

- `--no-prune` records only what is still the instance's.
- A record keeps the earlier identity while objects may carry it, and prune and delete accept both.
- A fixed field of a definition or a namespace suggests no delete; of a volume or claim it says that data can be lost.
- A deadline reads as a timeout, and a refused object is printed also when the apply stops on another error.

SemVer: PATCH.

## User stories

- As a user, I want an apply never to claim what is not mine, so that a later apply does not overwrite it.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `apply-pruning`: the record and the output of an apply.
- `deploy`: which identity a delete accepts.

## Impact

`internal/workflow/apply`, `internal/kubernetes` and `internal/inventory`.
