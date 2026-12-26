## Why

An instance applied without a provider still blocked the delete of that provider, and a signal near the end of an apply was lost: the command went on and exited 0.

## What Changes

- The provider delete check leaves out the contracts a CLI-applied instance skipped.
- A signal during the prune, the record write or the wait ends the apply with `interrupted` and a failure code.

SemVer: PATCH.

## User stories

- As a user, I want Ctrl-C to stop the command and say so.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `provider-registration`: who uses a provider.
- `deploy`: an interrupted apply.

## Impact

`internal/workflow/apply`.
