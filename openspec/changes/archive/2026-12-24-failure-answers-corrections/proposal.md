## Why

Some answers about failures claimed more than the command knew: a first publish was refused on a 403 listing, an unrelated refused dependency hid a broken import, a rate limit read as a login problem, and "no controller is running" was said beside the earlier controller. Some specs still stated the earlier exit codes.

## What Changes

- A 403 on the lookup before a publish is a warning.
- Only modules a failure names are asked about, a rate limit exits 3, and the registry's answer stays in the message.
- "No controller" is said only when it is certain.
- The exit codes of tidy and platform pull are stated as the commands give them.

SemVer: PATCH within the minor that carries the new codes.

## User stories

- As a publisher of a new module, I want my first publish to go through, so that a registry's habit does not block me.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `artifact-publishing`, `dependency-tidy`, `platform-pull`, `failure-exit-codes`: as above.

## Impact

`internal/cmdutil`, `internal/publish`, `internal/inventory`, `internal/kubernetes`, `internal/platform` and `docs/site`.
