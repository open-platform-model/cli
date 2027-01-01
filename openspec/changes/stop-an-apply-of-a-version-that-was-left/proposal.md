# Proposal

## Why

`opm instance rollback` leaves the files of the instance as they are. So the next `opm instance apply` of them brings the broken version back. When a job applies the files every night, the app is broken again in the morning, and nobody was asked.

## What Changes

- `opm instance apply` and `opm module apply` stop when they would apply exactly the version that somebody went back from: same module, same version, same values. They change nothing and exit 2.
- New flag `--allow-rolled-back` on both: apply it anyway.
- `opm instance rollback` says at its end that an apply of the version that was left stops.

SemVer: MINOR. One new flag. An apply that exits 2 now did not exist before `rollback`.

## User stories

- As an operator, I want a nightly apply not to break the app again that I have just repaired.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `instance-revisions`: an apply looks whether its version was left.
- `instance-rollback`: the command says what the next apply does.

## Impact

`internal/workflow/apply`, `opm instance apply`, `opm module apply`, `opm instance rollback`. It needs `LeftBehind` of the library.
