# Proposal

## Why

The record of an instance holds one version and one set of values, and an apply writes over both. Whoever breaks an app with an apply has to find the earlier values somewhere else. `kubectl rollout undo` brings back one object of the app and leaves the others as they are.

## What Changes

- `opm instance apply` and `opm module apply` remember each version that they apply, with its values, in `status.revisions` of the ModuleInstance. This is on from the start.
- New command `opm instance history <name>`: the versions of an instance, when each was applied, whether it was seen healthy, and which settings changed.
- New command `opm instance rollback <name> <revision>`: builds that version again from the record alone, applies it and waits until the app is healthy.

Not covered here, and each comes with a change of its own before the commands are released: finding out beforehand that a version cannot be built again in full, going back without a number, the limit per instance, the stop after a way back, instances of the controller, and going back by itself when an apply fails. Until then `rollback` refuses an instance of the controller.

SemVer: MINOR. Two new commands. No flag of an existing command changes. An apply does one more read and one more write when the version changed.

## User stories

- As an operator, I want to see which versions of an app ran and what changed between them, so that I know which one was good.
- As an operator, I want to bring one of them back with one command, so that my app works again before I have found the fault.

## Enhancement

None.

## Capabilities

### New Capabilities

- `instance-revisions`: what an apply remembers, and the command that shows it.
- `instance-rollback`: the command that brings an earlier version back.

### Modified Capabilities

- `instance-inventory`: the fields of the status that the CLI writes.

## Impact

`internal/inventory`, `internal/workflow/apply`, a new package `internal/workflow/rollback`, `internal/workflow/render`, `internal/platform`, `internal/cmd/instance`, the README, the glossary. It needs the package `opm/k8s/revisions` of the library and the field `status.revisions` of the controller's definition.
