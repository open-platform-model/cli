## Why

`opm instance delete` of a provider that other instances use removes its software and reports success. Their resources then have nothing that serves them, and the registration that stays stops the CLI from installing the provider again.

## What Changes

- The delete is refused before anything is written, exit code 2, and names the instances.
- A new flag, `--force-provider`, deletes it anyway. For a controller-managed instance it sets the annotation `opmodel.dev/force-provider-delete`.
- A delete of a provider that the CLI applies removes its registration too, or says what stays.

SemVer: MINOR.

## User stories

- As a platform operator, I want the delete of a provider in use to be refused, so that no app loses its provider by accident.
- As a platform operator, I want to force it, so that I can remove a broken provider.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `provider-registration`: what a delete does with a provider.

## Impact

`internal/cmd/instance`, `internal/workflow/apply`, `internal/inventory` and `docs/site`. New flag `--force-provider` on `opm instance delete`.
