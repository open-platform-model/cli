## Why

A dry run that got no answer let the apply go on, so it could remove Secret keys or delete a finished Job and then fail. A Job was deleted before the earlier objects were applied, and a task stored without an answer was run again.

## What Changes

- A dry run without an answer stops the apply before the first write.
- A finished Job is deleted only when the server accepts the new one, and in its own turn.
- A task that the server stored although the answer was lost is recorded.

SemVer: PATCH.

## User stories

- As a user, I want an apply that cannot finish to remove nothing.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `apply-preflight-gates`: answers of the check, and the order of a replacement.

## Impact

`internal/kubernetes`, `internal/workflow/apply`.
