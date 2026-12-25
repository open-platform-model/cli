## Why

An apply that the cluster refused for one object had already written the others, which could take a running app offline. `instance diff` hid added and removed fields and showed differences that do not exist. A changed one-time task could not be applied at all.

## What Changes

- An apply sends every object as a server-side dry run before the first write, and stops when one is refused.
- A refused change of a selector names the label that did it.
- A finished Job of the instance whose change Kubernetes refuses is replaced; a running one is never touched.
- `instance diff` compares the live object with the dry run of the apply.

SemVer: MINOR.

## User stories

- As a user, I want an apply that cannot finish to change nothing, and a diff that shows what the apply changes.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `apply-preflight-gates`: the dry run of every object, and the replacement of a finished Job.
- `inst-commands`: what `instance diff` compares.

## Impact

`internal/kubernetes`, `internal/workflow/apply`, `internal/cmd/instance`.
