## Why

A provider module installs software and renders a `TransformerRegistration`. Only the controller accepts and activates a registration, and never one of an instance with `spec.owner: cli`. So a registration that the CLI applies never works. The CLI has a large apply gate that judges such a registration anyway.

## What Changes

- An apply that the CLI executes installs the module and leaves its registration out, with one warning.
- It refuses the whole apply, exit code 2, when a registration of the instance serves the platform.
- `opm instance diff` of a CLI-owned instance leaves the registration out too.
- The provider upgrade gate is removed. `status.requiredContracts` is still written.

SemVer: MINOR.

## User stories

- As a user of the CLI, I want to install a provider's software and be told that it is not registered, so that I do not expect instances to use it.
- As a platform operator, I want the CLI not to upgrade a provider that serves apps, so that new software never runs beside the old catalog.

## Enhancement

None.

## Capabilities

### New Capabilities

- `provider-registration`: what a CLI apply and diff do with a `TransformerRegistration`.

### Modified Capabilities

- `apply-preflight-gates`: the provider upgrade gate is removed; the last gate is the serving registration check.

## Impact

`internal/workflow/apply`, `internal/cmd/instance`, `internal/inventory`, the two apply commands and `docs/site`. No new flag. The CLI no longer imports `opm/registration`.
