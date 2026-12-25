## Why

Commands on a controller-managed instance promised more than happened. A delete right after a hand-over removed only the record and said that the controller pruned the resources. Values that render nothing removed the whole app without a question, `--no-prune` and `--platform` were dropped in silence, and an apply could give an app that a `ModulePackage` installs a second owner.

## What Changes

- A delete waits for the controller to take the instance over, refuses when it does not, and counts only what a read shows to be gone.
- An apply that would remove everything needs `--force`, `--no-prune` is refused under `spec.prune`, `--platform` is warned about, and the dry run lists what the controller removes.
- An apply is refused when a `ModulePackage` in the namespace has the same identity.

SemVer: MINOR.

## User stories

- As a user, I want `opm` to say and do the same for an instance the controller manages, so that nothing is removed or left behind without my knowing.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `inventory-ownership`: delete and apply of a controller-owned instance.
- `apply-pruning`: the second owner.

## Impact

`internal/workflow/apply`, `internal/cmd/instance`, `internal/inventory`.
