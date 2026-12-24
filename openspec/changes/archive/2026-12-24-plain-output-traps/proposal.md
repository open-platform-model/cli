## Why

Several outputs mislead a new user: a dry run says "pushing", a delete says all resources are gone while one still exists, an ignored flag is silent, the verdict of `platform check` hides under a long list, and an empty folder answers in the words of the CUE loader.

## What Changes

- The dry run of publish says that nothing was pushed, and a hint that names a command includes the directory.
- `--out-dir` without `--split` and older files beside a split are warned about.
- The tree header shows path and version apart.
- A delete without `--wait` says what was asked for, not that all is gone. `controller uninstall` says what stays.
- `platform check` puts the verdict first and lists every contract only with `--verbose`.
- `catalog registry check` names the form it wants. A repair by `module init` writes the dependencies.
- A folder that is no module or instance is named with the command that creates one.

SemVer: MINOR.

## User stories

- As a new user, I want each message to say what happened and what to do, so that I do not need to know the tool inside.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform-check`, `cmd-structure`, `artifact-publishing`, `catalog-registry-check`, `template-modules`, `deploy`, `controller-lifecycle`, `mod-tree`: what their output says.

## Impact

`internal/cmd`, `internal/cmdutil`, `internal/platform`, `internal/publish`, `internal/output`, `internal/scaffold`, `internal/kubernetes`, `internal/workflow/render` and `docs/site`. No flag is added or removed.
