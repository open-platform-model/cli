## Why

With `-o json`, an empty `instance list` printed a sentence and a build of nothing printed nothing, so a script failed exactly on the empty case.

## What Changes

- `instance list` prints an empty list for `-o json` and `-o yaml`.
- `instance build` and `module build` print an empty list when the render holds no resource.

SemVer: PATCH.

## User stories

- As a script author, I want an empty result to parse.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `mod-list`: the empty result in structured output.

## Impact

`internal/cmd/instance`, `internal/output`.
