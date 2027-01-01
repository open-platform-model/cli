# Proposal

## Why

The files of an instance can set fields beside the settings of its module, such as a memory limit that the module has no setting for. The CLI applies them. The `ModuleInstance` holds only the module and the values, so the controller never sees them. Today `opm instance apply` of an instance of the controller reports a success and the limit is not there, and `opm instance diff` shows it as a change that is still to come, for ever.

## What Changes

- `opm instance apply` of an instance that the controller has builds the instance a second time as the controller will, from the module and the values alone. It names each field that only the files set, as a warning, and then writes the settings as before. So does `--dry-run`.
- `opm instance diff` of such an instance compares the cluster with that second build, and lists the fields of the files apart, as what the controller will not apply.
- An instance of the CLI, and `opm module apply`, which has no files, behave as before.

The command takes some seconds longer, because it builds twice. No flag and no exit code changes.

SemVer: PATCH by itself. It is a part of the move of an instance, which is MINOR.

## User stories

- As somebody who adds a memory limit in the files of an app of the controller, I want to hear that it will not arrive, and where.
- As the operator of an app, I want `diff` to be empty when the controller has nothing left to do.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `inventory-ownership`: what an apply of an instance of the controller says.
- `inst-commands`: what a diff of an instance of the controller compares.

## Impact

`internal/workflow/render`, `internal/kubernetes` (a comparison of two builds of one object), `internal/workflow/apply`, `internal/cmd/instance`. No new module: the comparison of Kubernetes is in `client-go`.
