## Why

Several messages named a command or flag that did not work, the login command of a registry without TLS failed, and the AGE column was the time since the last apply.

## What Changes

- The login hint names the host that refused, with `+insecure` for plain HTTP, or every host.
- The hints of an empty render, of an unfinished apply of the controller and of a missing instance name a way that works.
- The `AGE` column of `instance list` is now `APPLIED`. The field names of json and yaml stay.
- A test runs every hinted command against the command tree.

SemVer: PATCH.

## User stories

- As a user, I want to copy the command from a message and run it.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `mod-list`: the column name.

## Impact

`internal/config`, `internal/cmdutil`, `internal/kubernetes`, `internal/workflow`, `internal/modref`, `internal/publish`.
