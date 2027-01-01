# Proposal

## Why

The controller builds an app from its ModuleInstance alone: the module, its version and the values. A move can therefore change a running app without a word. What somebody scaled by hand is scaled back. A memory limit that only the files of the instance set is gone, and the pods restart. A move that cannot work, because no controller runs or the module is not in a registry, is found out only after minutes of waiting.

## What Changes

- Before a move to the controller, the command builds the app from the ModuleInstance alone and compares it with the running objects. A difference stops the move, and each one is shown with its field.
- `--force` accepts what was changed by hand in the running app. It accepts nothing else. Fields that only the files of the instance set stop the move with `--force` too.
- These stop a move to the controller: no controller runs, the instance is suspended, its last apply did not finish, its module is not in a registry or does not build, the app would start on another disk, or the cluster refuses what the controller would apply.
- These stop a move to the CLI: Flux or Argo CD writes the ModuleInstance, or the instance is a provider, which only the controller can register.
- The instance of the controller itself is moved in neither direction.
- All checks run before the first write, and all that fail are shown together. The exit code is 2, and nothing has changed.
- `--dry-run` runs the checks and ends with their exit code.

SemVer: MINOR, as a part of the new command `opm instance handoff`, which is not released yet.

## User stories

- As an operator, I want to see what a move would change in my running app, so that I can decide before it happens.
- As an operator, I want to keep what I changed by hand until I have put it into the values.
- As an operator, I want every reason at once, so that I do not repeat the command for each.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `instance-handoff`: the checks before a move, `--force` and `--dry-run`.

## Impact

`internal/workflow/handoff`, `internal/workflow/render` (a build from the ModuleInstance alone), `internal/kubernetes` (a comparison by field), `internal/inventory`. Command: `opm instance handoff`.
