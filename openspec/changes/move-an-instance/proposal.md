# Proposal

## Why

An instance is looked after by the CLI or by the controller, and `spec.owner` of its ModuleInstance says by which. No command changes that. Whoever wants the controller to take over an instance patches three fields by hand, and whoever wants it back also has to remove a finalizer: without that, a later `opm instance delete` hangs when the controller is gone.

## What Changes

- New command `opm instance handoff <name> --to controller|cli`.
- To the controller: it writes the owner, the ServiceAccount from `--service-account` and, when the instance says nothing about it, `spec.prune: true`, all in one write. Then it waits until the controller has applied the instance.
- To the CLI: it writes the owner, waits until the controller has let go and removes the controller's finalizer. No object of the instance is touched.
- The wait for the controller, which `opm instance apply` uses too, no longer ends while the controller is still at work. Before, it could report "did not reconcile" for an instance that was ready seconds later.

Not covered here, and each comes with a change of its own before the command is released: the checks before the move, the dry run, and taking the instance back when the controller cannot do its work.

SemVer: MINOR. One new command. No flag of an existing command changes, and an instance that nobody moves behaves as before.

## User stories

- As an operator, I want to give a running instance to the controller with one command, so that I do not have to know which fields to patch.
- As an operator, I want to take it back with one command, so that trying the controller costs nothing.
- As an operator, I want to read what happened to the objects, so that I know that no pod restarted.

## Enhancement

None.

## Capabilities

### New Capabilities

- `instance-handoff`: the command that moves an instance between the CLI and the controller.

### Modified Capabilities

- `inventory-ownership`: one command may change `spec.owner` now, and the wait for a reconcile goes on while the controller is at work.

## Impact

`internal/cmd/instance`, a new package `internal/workflow/handoff`, `internal/inventory`. The README, the page `provider-not-registered` and the upgrade notes say today that no command changes the owner.
