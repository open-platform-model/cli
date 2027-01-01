# Proposal

## Why

`opm instance apply` reads who owns an instance when it starts and writes that owner again when it ends. An apply takes from seconds to minutes. When somebody moves the instance with `opm instance handoff` in between, the apply takes the move back without a word, and the CLI and the controller both applied the app.

## What Changes

- An apply writes its record only while the instance still has the owner that it had at the start. Else it writes nothing to the record, says who has the instance now and exits 1.
- It looks at the owner also before its first change and before it deletes an object that the module no longer has.
- The output names the objects that this apply created and that no record lists, and says to run the apply again, which hands the version to the present owner.
- The same holds for an apply of an instance that the controller has, when the instance moves to the CLI in between.

SemVer: PATCH by itself. It is a part of the move of an instance, which is MINOR.

## User stories

- As an operator, I want a move to hold, also when a pipeline applies the same instance at that moment.
- As the owner of that pipeline, I want it to fail and to say what to do, and not to report a success.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `inventory-ownership`: an apply that meets a move.
- `apply-pruning`, `deploy`: a failed or interrupted apply records what it applied only while it still has the instance.

## Impact

`internal/inventory` (the write of the spec), `internal/workflow/apply`. Commands: `opm instance apply`, `opm module apply`.
