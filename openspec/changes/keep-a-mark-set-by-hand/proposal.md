## Why

A module can set the annotation `opmodel.dev/keep` to `false`. When a person marks such an object with `kubectl annotate`, the next apply writes `false` again, without a word, and the next delete takes the object. The person believes that the object is safe.

## What Changes

- `opm instance apply` and `opm module apply` leave a mark that was set by hand on an object whose module sets `false` or any other value. Only a person takes it off again.
- The dry run of each and `opm instance diff` treat such an object in the same way, so they report no change of the annotation.
- A mark that an earlier version of the module set is still taken off by a version that sets `false`.
- The question of a delete prints the `kubectl annotate` command with `--overwrite` for an object that carries the annotation already. Without it, `kubectl` refuses the command.

SemVer: MINOR.

## User stories

- As a person who marked a database by hand, I want the mark to stay whatever the module says, so that a later delete does not take the database.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `apply-pruning`: the apply and its dry run leave a mark that was set by hand.
- `inst-commands`: the diff compares with what such an apply stores.
- `deploy`: the command in the question of a delete overwrites a value that is there.

## Impact

`internal/kubernetes`, `internal/cmd/instance` and the page "Kept PersistentVolumeClaims".
