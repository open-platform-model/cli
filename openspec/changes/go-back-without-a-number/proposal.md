# Proposal

## Why

Somebody whose app is broken wants the last version that worked, and has to look for its number first. An instance that an earlier release applied has no list, so the first change after the update would be one that nobody can take back. And the number of versions that stay, and with them their values, is fixed.

## What Changes

- `opm instance rollback <name>` without a number goes to the last version that was healthy. It names that version and those that it passes over.
- The version that ran before is added to the list when an apply changes an instance whose list does not have it: after the update from an earlier release, or when an earlier release applied in between.
- `spec.revisionHistoryLimit` of the ModuleInstance says how many versions stay. With `0` nothing is remembered, and the next apply removes what is there.
- A version whose values are too large to keep says so, in the apply, in `opm instance history` and when somebody wants it back.

SemVer: MINOR. The number of `opm instance rollback` becomes optional.

## User stories

- As an operator, I want to type one short command and have the last version back that worked.
- As an operator, I want to take the first change after the update back too.
- As an operator, I want to keep no earlier values in the cluster.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `instance-revisions`: the version from before the update, the limit per instance, and values that are too large.
- `instance-rollback`: going back without a number.

## Impact

`internal/inventory`, `internal/workflow/apply`, `internal/workflow/rollback` and both commands. It needs `LastHealthy` of the library.
