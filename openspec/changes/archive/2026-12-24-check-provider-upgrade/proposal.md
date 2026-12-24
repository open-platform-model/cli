## Why

The controller checks a `TransformerRegistration` after it is installed. `opm instance apply` and `opm module apply` install by themselves, so a provider upgrade that the controller then refuses leaves the new software beside no usable catalog, and every instance that needs the provider cannot be updated.

The CLI also does not write `status.requiredContracts`, so an instance that it installed is not counted when somebody asks who needs a provider.

## What Changes

- A new apply gate judges a rendered `TransformerRegistration` before the first write, with the rules of the library. It refuses the whole apply, exit code 2, when instances would lose a contract that they require.
- A CLI apply records `status.requiredContracts` on the `ModuleInstance`.

SemVer: PATCH.

## User stories

- As a platform operator, I want a provider upgrade that would strand apps to change nothing, so that the old provider goes on working.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `apply-preflight-gates`: the provider upgrade gate, its place in the order, and its dry run.
- `instance-inventory`: the CLI records the contracts that an instance requires.

## Impact

`internal/workflow/apply`, `internal/inventory`, `internal/workflow/render`, the two apply commands and `docs/site`. No new flag. It needs a library release that has `opm/registration`.
