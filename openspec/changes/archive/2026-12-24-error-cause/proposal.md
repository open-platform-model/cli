## Why

The grouped validation output prints only the outermost message of a CUE error that wraps another one. A missing embed file prints as `@embed`, and the user cannot tell which file is missing or why.

## What Changes

- The grouped output (`GroupedErrorsFromError` in `pkg/errors`, used by the render and validation failures of `opm module` and `opm instance` commands and by `opm platform check`) prints the message of the error and of every error it wraps.
- No message is printed a second time, and paths and positions are shown as before.
- An error that wraps nothing prints as before.

SemVer: PATCH.

## User stories

- As a module author, I want the whole cause of an error, so that I can fix it without a second tool.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `validation-output`: a grouped message carries the causes of a wrapped error.

## Impact

`pkg/errors`. Exit codes, flags and the grouped layout do not change. Errors that differ only in their cause now form separate groups.
