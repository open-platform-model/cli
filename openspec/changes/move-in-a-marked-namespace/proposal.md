# Proposal

## Why

The annotations `opmodel.dev/suspend` and `opmodel.dev/prune` on a namespace hold for every app of the controller there. The move of an instance does not know them. It gives an app to the controller that will not apply it, waits, and takes it back. And it sets `spec.prune: true` although the namespace already says what a delete does.

## What Changes

- The move to the controller is refused in a namespace that `opmodel.dev/suspend` suspends, before anything changes. The move back to the CLI works there.
- The move sets `spec.prune: true` only when neither the instance nor the namespace says something about deleting.
- At the end the command says what a delete of the instance will do and what decides it: `spec.prune`, the annotation, or the default of the controller. When the controller has not said it yet, the command says that.
- The checks of the move take it from the same answer whether the controller deletes objects.

SemVer: PATCH by itself. It is a part of the move of an instance, which is MINOR.

## User stories

- As somebody who suspended a namespace for a maintenance, I want no app to come under the controller there by accident, and every app to be able to leave.
- As somebody who protects a namespace, I want a moved app to follow the namespace, and to read at the end of the move what a delete will do.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `instance-handoff`: the checks, the write and the report of a move in a namespace with an annotation.

## Impact

`internal/workflow/handoff`, `internal/inventory` (a read of the annotations that gives its error), `internal/cmd/instance`.
