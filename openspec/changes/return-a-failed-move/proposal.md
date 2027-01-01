# Proposal

## Why

A move to the controller can fail after the owner was changed: the ServiceAccount does not exist or has no rights, the registry does not have the version, or somebody presses Ctrl-C. Today the instance then stays with a controller that cannot change it, and the CLI no longer applies it either. So nobody can change the app until somebody repairs the record by hand.

## What Changes

- A move to the controller that fails is taken back by the command that began it. The owner, the ServiceAccount and `spec.prune` have the values from before, and the controller's finalizer is gone. The command says why, and exits 1.
- This holds for a controller that gives up, for the time limit, for Ctrl-C and for a write whose answer was lost. It does not hold when somebody else changed the owner or deleted the instance: then they have the last word.
- `Ready=True` alone no longer ends the move. A controller with an account that may only read reports it too, because nothing had to change, and fails at the next version.
- The way back to the CLI no longer waits for the whole `--timeout` when the controller is installed and no pod of it is ready.

SemVer: MINOR, as a part of the new command `opm instance handoff`, which is not released yet.

## User stories

- As an operator, I want a move that fails to leave things as they were, so that I can still change my app.
- As an operator, I want to read why it failed, so that I can repair it and try again.
- As an operator with a broken controller, I want to take my instances back, so that I can work without it.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `instance-handoff`: a failed move goes back, and what counts as done.

## Impact

`internal/workflow/handoff`, `internal/inventory`. Command: `opm instance handoff`.
