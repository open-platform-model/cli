# Proposal

## Why

`opm instance diff` renders every instance as the cli, so on an instance that the controller owns it shows `app.kubernetes.io/managed-by` changing from `opm-controller` to `opm-cli`. The apply never makes that change: on such an instance it only edits the spec, and the controller keeps stamping `opm-controller`. The false line hides the real changes and makes the user doubt the apply before 1.0.0.

Part of https://github.com/open-platform-model/cli/issues/430

## What Changes

- `opm instance diff` reads the ModuleInstance of the instance before the render. When the instance is controller-owned, it renders with the controller's runtime name, so the diff shows what the controller will apply.
- When the ModuleInstance cannot be read for a reason other than NotFound, the diff warns that the managed-by line may be wrong, renders as the cli and keeps its exit codes.
- The instance-file render takes an optional runtime-name chooser. Every other command passes none and keeps `opm-cli`.

SemVer class: PATCH (a bug fix). On the beta line it ships as the next `beta.N`.

## User stories

- As an operator of a controller-owned instance, I want `opm instance diff` to show only what the apply changes, so that I can trust the diff before I apply.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `inst-commands`: `opm instance diff` renders a controller-owned instance with the controller runtime name, and warns when it cannot read the owner.
- `instance-identity-labeling`: the rule that every cli render stamps `opm-cli` gets one stated exception, the diff of a controller-owned instance.

## Enhancement

None.

## Impact

- `internal/workflow/render/`: the instance-file render options and the render input.
- `internal/cmd/instance/diff.go`: the owner read before the render.
- No new flag, no new dependency, no change to exit codes.
