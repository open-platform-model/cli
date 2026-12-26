## Why

`instance events --watch` read the instance's objects once, so the events of pods that started later were hidden and a failing rollout looked quiet.

## What Changes

- Watch mode follows the objects that start after the command: those owned by an object of the instance, and an instance object created again under its name.

SemVer: PATCH.

## User stories

- As a user watching an upgrade, I want to see why the new pods fail.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `mod-events`: watch mode follows later objects.

## Impact

`internal/kubernetes`, `internal/workflow/query`, `internal/cmd/instance`.
