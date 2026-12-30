## Why

An administrator can put `opmodel.dev/suspend` and `opmodel.dev/prune` on a Namespace. The controller follows them. `opm` knows neither: it changes the apps of a suspended namespace without a word, and before a delete it says what the controller will do from `spec.prune` alone, which can be wrong now.

## What Changes

- `opm instance apply` and `opm module apply` warn when the namespace is suspended. For an app the CLI owns they also warn before they remove objects that `opmodel.dev/prune` protects. They go on.
- `opm instance delete` of an app the CLI owns names the annotations that speak against it in its question, or as warnings when it asks nothing. It goes on.
- For an app the controller owns, `opm instance delete`, `opm instance diff`, the dry run of an apply and the refusal of `--no-prune` follow `status.prune`, where the controller reports what counts, and say what decided it.
- A value of an annotation that is neither `"true"` nor `"false"` is named in the same messages.

No command, flag or exit code is added, and JSON and YAML output stay as they are. A user who may not read the Namespace gets no warning.

SemVer: MINOR.

## User stories

- As an administrator, I want everybody who changes an app by hand in a namespace I suspended to be told, so that nobody does it unknowingly.
- As a user, I want `opm` to tell me before a delete whether the objects go, and why, so that I can trust the answer.

## Capabilities

### New Capabilities

- `namespace-annotations`: what `opm` says about the annotations of a Namespace, and how it reads what the controller does.

### Modified Capabilities

- `inventory-ownership`, `deploy`, `inst-commands`: where they name `spec.prune` as what decides, the value that counts decides.

## Enhancement

None.

## Impact

- `internal/inventory` (the record and the read of the Namespace), `internal/workflow/apply`, `internal/cmd/instance`, `internal/cmd/module` (help). The library must have the two functions that read the annotations.
