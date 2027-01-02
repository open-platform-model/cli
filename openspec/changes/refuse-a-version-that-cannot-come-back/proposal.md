# Proposal

## Why

`opm instance rollback` builds a version from its module and its values. The files of an instance can set more, such as a memory limit, and a module can come from a folder. Then the command brings back something else than what ran, without a word.

## What Changes

- An apply that changes an instance that the CLI looks after builds it a second time, from what its revision holds alone, and notes in the revision whether that gives the same objects. When it does not, one line says so and why. Such an apply takes up to a few seconds longer.
- `opm instance rollback` refuses a version that cannot come back in full, before any change. It names what is missing.
- It also refuses when a mark `opmodel.dev/keep` that only the files of the instance set would get lost, when Flux or Argo CD writes the ModuleInstance, and for the controller's own instance.
- When only the catalog is another one than at that time, it says so and goes on.
- An apply of files that got such a field after a way back is no longer stopped: they have changed.
- `opm instance history` shows which versions can come back only from their files.

SemVer: MINOR.

## User stories

- As an operator, I want to go back to exactly what ran, or to be told why that is not possible.
- As an operator, I want to know right after an apply that this version cannot be brought back later.
- As an operator, I want no object to lose its protection because I go back.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `instance-revisions`: whether the record alone can build a version is checked and shown.
- `instance-rollback`: what is refused and what is named.

## Impact

`internal/workflow/apply`, `internal/workflow/render`, `internal/workflow/rollback`, `internal/inventory` and the commands `apply`, `history` and `rollback`. It needs the library to tell versions apart that only the files change.
