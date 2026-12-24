## Why

`-f prod.yaml` on an instance command was accepted and had no effect: the file is no CUE, and nothing said so. A registry that accepts the connection and never answers made every command wait for ever, with no output.

## What Changes

- Every `-f/--values` flag takes CUE, JSON and YAML files, also mixed. JSON and YAML are plain data.
- A values file that cannot be applied in full is refused, with its name and line.
- A CUE values file with an unused field beside `values` gives a warning that names the field.
- The registry clients that the CLI builds itself (version lookup, publish, scaffold) stop waiting for a silent registry after one minute, like those of the library.

SemVer: minor. A JSON or YAML file that had no effect before now has one.

## User stories

- As a user who comes from Helm, I want to pass a YAML values file, so that I do not have to rewrite it.
- As a user, I want a file that has no effect to be an error or a warning, so that I do not deploy the wrong values.
- As a user in CI, I want a silent registry to fail with its name, so that the job does not hang.

## Enhancement

None.

## Capabilities

### New Capabilities

- `values-files`: which files `-f/--values` takes and what they mean.

### Modified Capabilities

- `controller-lifecycle`: install takes the same formats.
- `mod-vet`: vet takes the same formats.

## Impact

`internal/workflow/render`, `internal/controller`, `internal/cmdutil`, `internal/modref`, `internal/publish`, `internal/scaffold`, and the install page. Needs library 1.2.0.
