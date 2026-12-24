## Why

The cli printed CUE's own words for a wrong value: internal paths, one entry per branch of a choice, and a dozen positions in module files for one line of the user's. The text of such an error can also quote a secret. Library 1.3.0 reads findings from a kernel error.

## What Changes

- Every command prints a kernel or CUE error as findings: one sentence per problem, the user's file and line, at most one place in a module.
- The text of the error is never printed.
- `controller install` names the file, or the recorded values, that set a refused value.
- The cli's own grouping of CUE errors and its override hint are removed. The exported helpers of `pkg/errors` stay, marked deprecated.

SemVer: MINOR. Error texts change; exit codes do not.

## User stories

- As a new user, I want to read which of my fields is wrong and why, so that I can fix it.
- As an operator, I want no secret in a log, so that I can share it.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `validation-output`, `cmdutil`, `kernel-render`, `platform-check`: what a failed load or render prints.

## Impact

`internal/findings` (new), `internal/cmdutil`, `internal/workflow/render`, `internal/controller`, `internal/cmd` and `docs/site`. No flag changes.
