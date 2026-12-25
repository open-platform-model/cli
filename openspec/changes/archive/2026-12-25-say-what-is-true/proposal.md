## Why

A login said "written" when no later command could use it, a named config file that did not exist was ignored, `platform check` passed a Platform the controller refused, a panic of the evaluator printed a trace, and a missing service account was not mentioned.

## What Changes

- `registry login` writes through the configured credential helper and reads the credential back.
- A missing config file named by `--config` or `OPM_CONFIG` is refused.
- `platform check` judges what the cluster's Platform asks for and fails when the controller refused it.
- A panic ends in one sentence.
- An apply warns about a service account that nothing creates.

SemVer: MINOR.

## User stories

- As a user, I want a success message to mean that the thing works.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `registry-login`, `config`, `platform-check`, `failure-exit-codes`, `apply-preflight-gates`.

## Impact

`internal/dockercfg`, `internal/cmd/registry`, `internal/config`, `internal/platform`, `internal/cmd/platform`, `internal/cmd`, `internal/workflow/apply`.
