## Why

The question before a delete says "PersistentVolumeClaims are kept". That is not true for a claim that belongs to an object the delete removes: Kubernetes deletes the claim, and the data on it, when its last owner is gone. A database operator makes such claims, and the inventory does not list them. The question also does not name the objects that the annotation `opmodel.dev/keep` holds, and it does not tell a user that the controller in the cluster is too old to know the annotation.

## What Changes

- The question of `opm instance delete` names each marked object that stays, and each `PersistentVolumeClaim` that belongs directly to an object about to be deleted, with the `kubectl annotate` command that marks the owner.
- When the claims cannot be read, the question says so. It never says that nothing else is lost.
- With `--yes`, and in a dry run, the same lines are printed as warnings, and the command goes on.
- The question says "the PersistentVolumeClaims it tracks are kept".
- For a controller-managed instance with `spec.prune`, the question says it when the controller is older than the annotation. The delete, the diff and the dry run of an apply name what the controller keeps.
- A first install that finds only marked objects prints one short line, that it takes them back, in place of the first-install warning. When it finds others too, the warning counts only those.

SemVer: MINOR. No flag and no exit code changes, and the same objects are deleted.

## User stories

- As a person who deletes an app with a database, I want to know before I answer that its disk goes too, and what I can do about it.
- As a person whose cluster runs an older controller, I want to know that the mark does not help there.
- As a person who installs an app again, I do not want a long warning about the objects I kept on purpose.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `deploy`: the question, the run without a question and the closing text of a delete.
- `apply-pruning`: the first-install warning.
- `inst-commands`: the diff of a controller-managed instance.
- `inventory-ownership`: the dry run of an apply of a controller-managed instance.

## Impact

`internal/kubernetes`, `internal/inventory`, `internal/workflow/apply` and `internal/cmd/instance`. The delete lists `persistentvolumeclaims` in the namespaces of the objects it removes. For a controller-managed instance with `spec.prune` it reads the `Platform`. Without these rights the delete works as before.
