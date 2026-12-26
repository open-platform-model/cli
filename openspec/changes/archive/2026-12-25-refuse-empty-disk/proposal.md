## Why

A new version can mount another claim than the one that holds an app's data. The app then starts on an empty disk and reports Ready, while its data stays behind.

## What Changes

- `instance apply` and `module apply` refuse such a version before the first write, also on a dry run and on a controller-managed instance.
- `instance diff` shows the same refusal after the differences.
- No flag lifts the refusal. The rule and the words are the library's.

SemVer: MINOR.

## User stories

- As a user of a stateful app, I want OPM to refuse an upgrade that would start it empty, so that I can move the disk first.

## Enhancement

None.

## Capabilities

### New Capabilities

- `disk-guard`: the refusal of a version that would leave an app's data behind.

### Modified Capabilities

None.

## Impact

`internal/kubernetes`, `internal/workflow/apply`, `internal/cmd/instance`, `internal/cmd/module`.
