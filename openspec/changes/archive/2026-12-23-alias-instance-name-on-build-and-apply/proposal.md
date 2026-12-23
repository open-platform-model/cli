## Why

`opm module build` and `opm module apply` accepted `--instance-name` and ignored it. An apply then deployed the module under the default name, not the name the user asked for (open-platform-model/cli issue 288).

## What Changes

- On `module build` and `module apply`, `--instance-name` is a deprecated spelling of `--name`, as it is on `module vet`.
- Passing both flags is a usage error.
- `--name` keeps its behaviour, help text and default.

SemVer: PATCH.

## User stories

- As a module author, I want `--instance-name` to name the instance, so that an apply does not land under another name.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `module-synthetic-instance`: `--instance-name` names the synthetic instance on build and apply.

## Impact

`internal/cmd/module` (`build`, `apply` and `vet` share the flag setup).
