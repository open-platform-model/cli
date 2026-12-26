## Why

A user who upgrades `opm` and makes a new module meets a `Platform` without catalog 5, and the refusal did not say which catalog is missing. A review also found advice and edge cases that were wrong.

## What Changes

- A refused render gets one hint when the module depends on a catalog major that the platform does not have.
- `opm module init` says when the module uses catalog 5.
- The warning about a catalog left out of a new Platform says what must happen first.
- `--catalog-prerelease` takes the newest release of a major with no prerelease.
- The cascade moves both majors of a file that pins both.

SemVer: MINOR.

## User stories

- As a user with an older Platform, I want the refusal to say which catalog to add.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `kernel-render`: the hint for a missing catalog major.
- `controller-lifecycle`: the advice of the warning.
- `platform-resolution`: prerelease mode keeps each major.
- `template-modules`: init names catalog 5.
- `deps-cascade`: a file with both majors.

## Impact

`internal/workflow/render`, `internal/platform`, `internal/cmd/module`, `.tasks/cascade/`.
