## Why

Refusals named an instance by a UUID that nobody can look up, and `apply` of a controller-managed instance waited out its timeout, and `status` said the controller reconciles it, in a cluster with no controller.

## What Changes

- Instances are named by namespace and name, also when addressed by UUID and in refusals and prune reasons.
- `apply` and `status` say when no controller is running, and warn when that cannot be told.

SemVer: MINOR.

## User stories

- As a user of the controller, I want to read that nothing applies my change, so that I do not wait for it.
- As a user of a shared cluster, I want to read which instance owns an object, so that I can act on it.

## Enhancement

None.

## Capabilities

### New Capabilities

- `failure-exit-codes`: how commands name an instance and a missing controller.

### Modified Capabilities

None.

## Impact

`internal/inventory`, `internal/workflow`, `internal/cmd/instance`, `internal/kubernetes`, `internal/controller` and `docs/site`. JSON output only gains fields.
