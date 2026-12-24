## Why

`opm instance status` and `list` judge a controller-managed instance only by the health of what was applied. An instance that the controller reports as failed reads as `Ready`, and one that was never applied reads as not found. `opm instance diff` words every orphan as removed, also what apply keeps, and compares nothing when the render is empty.

## What Changes

- The `Ready` condition of a controller-managed instance decides the headline of `status` and `list`. A condition of an older spec counts as not yet known.
- An instance that tracks no resource is shown by `status`, `list`, `tree` and `events`. `events` also lists the events of the `ModuleInstance`.
- `diff` says of each orphan what the next apply does, by the rules of apply, and accepts `--no-prune` and `--delete-data`.

SemVer: MINOR.

## User stories

- As a user of the controller, I want `status` to say that my change failed, so that a script does not pass on a broken instance.
- As a user with data on a volume claim, I want `diff` to say that it is kept, so that I do not fear for the data.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `mod-status`, `status-exit-codes`, `inventory-listing`: the controller verdict and the empty instance.
- `mod-events`, `mod-tree`: the empty instance.
- `inst-commands`: what `diff` says of an orphan.

## Impact

`internal/workflow/query`, `internal/kubernetes`, `internal/inventory`, `internal/cmd/instance` and `docs/site`. New flags `--no-prune` and `--delete-data` on `opm instance diff`. JSON output only gains fields.
