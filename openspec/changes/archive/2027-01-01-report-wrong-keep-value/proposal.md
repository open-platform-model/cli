## Why

Only `true` and `false` are allowed for the annotation `opmodel.dev/keep`. Another value, such as `ture`, keeps the object, because an object that stayed by mistake can be deleted later. But nobody learns of the mistake: an object that carries `False` stays although its author wanted it to go. The help and the site pages also do not describe the annotation.

## What Changes

- `opm instance apply`, `opm module apply`, `opm instance delete` and `opm instance diff`, and each dry run, warn once for each object whose annotation has another value. The warning names the object, the value and the two allowed ones. The command goes on, and its exit code does not change.
- For an instance that the controller manages, an apply reports only the values that the module sets, and each warning says what the controller in the cluster does with such an object.
- The help of `opm instance delete` and `opm controller uninstall`, the page "Kept PersistentVolumeClaims", the upgrade notes and the glossary describe the annotation.

SemVer: MINOR. No object is treated differently.

## User stories

- As a person who mistyped the value, I want to read which object it is and what is allowed.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `deploy`: the delete reports a wrong value.
- `apply-pruning`: the apply and its dry run report a wrong value.
- `inst-commands`: the diff reports a wrong value.
- `inventory-ownership`: an apply of a controller-managed instance reports the values of the module.

## Impact

`internal/kubernetes`, `internal/inventory`, `internal/workflow/apply`, `internal/cmd`, `docs/site` and `GLOSSARY.md`.
