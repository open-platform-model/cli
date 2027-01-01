## Why

The library no longer deletes an object that carries the annotation `opmodel.dev/keep=true`. `opm` takes that rule in with the new library, but its output and its list of objects do not know it: a marked object is a yellow `left behind` with the advice to delete it, and `--no-prune` would drop it from the inventory.

## What Changes

- `opm instance delete`, `opm instance apply`, `opm module apply` and the dry run of each print `= kept` for a marked object, without a warning. A delete that kept marked objects ends with the `kubectl delete` command for each.
- A marked `PersistentVolumeClaim` stays also with `--delete-data`. When a new version no longer contains it, it leaves the inventory with and without that flag.
- `--no-prune` keeps a marked object in the inventory, as every other object of the instance.
- `opm instance diff` says `kept: marked with opmodel.dev/keep`.
- A kept object gets the new identity when the identity of the instance changes, and a finished marked `Job` is replaced as before.
- `opm controller uninstall` counts a marked object as kept, and does not go on when the mark holds the controller's own Deployment.

Not in this change: the question before a delete, the report of a value that is not allowed, and instances that the controller manages.

SemVer: MINOR. Without the annotation the same objects are deleted, kept and recorded as before.

## User stories

- As a person who marked a database, I want the delete to tell me that it stayed and how to delete it, so that I do not take it for a failure.
- As a module author, I want an object that I marked to outlive the version that drops it.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `deploy`: the delete reports a marked object as kept.
- `apply-pruning`: the prune, its preview and the inventory know the mark.
- `inst-commands`: the diff names the mark.
- `controller-lifecycle`: the uninstall counts kept objects apart.
- `apply-preflight-gates`: a finished marked task is replaced.

## Impact

`internal/kubernetes`, `internal/inventory`, `internal/workflow/apply`, `internal/controller`, `internal/cmd/instance`, `internal/cmd/controller`, and the pin of the library in `go.mod`.
