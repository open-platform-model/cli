## Why

The repair hint of `module init` creates a second module inside the module. A scaffold on a `@v2` path fails vet at once. Some names end in an internal error. `instance init --dir` needs parents that exist. A `-f` file that changes a value of `values.cue` fails with a conflict that does not say why.

## What Changes

- `module init` does not scaffold below the current module, and its repair hint names the directory.
- A scaffold starts at a version within the major of its path.
- A CUE keyword, `identity`, a name over 63 characters and a major with a leading zero are refused at the start.
- `instance init` creates the parents of `--dir`.
- A conflict between a `-f` file and `values.cue` says that values files cannot override.

SemVer: MINOR.

## User stories

- As a module author, I want a scaffold that passes vet, so that I can start to work.
- As a user of an instance package, I want to know why my values file is refused, so that I can change the right file.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `template-modules`: names, the initial version and no nested scaffold.
- `instance-init`: missing parents are created.
- `validation-output`: the override hint.

## Impact

`internal/scaffold`, `internal/cmd/module`, `internal/instinit`, `internal/workflow/render`.
