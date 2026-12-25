## Why

An app that Flux installs through a ModulePackage was reported as not found, and a drifted instance read as Ready with no word of the drift.

## What Changes

- A not-found answer names the ModulePackage that installs the app, and `instance list` notes the packages it does not list.
- `instance status` prints the controller's drift message.

SemVer: MINOR.

## User stories

- As a user, I want to know which object installs an app and which object drifted.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `mod-status`: packages and drift.

## Impact

`internal/inventory`, `internal/workflow/query`, `internal/cmd/instance`, `internal/kubernetes`.
