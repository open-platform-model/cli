## Why

The same failure reads differently in each command. A cluster that cannot be reached exits 1 in `apply` and 3 in `status`. A broken module exits 1 in `vet` and 2 in `build`, and `vet` names no line. A registry that denies access is reported as "has no published versions". A new user and a script cannot tell what happened.

## What Changes

- One table of failures and exit codes for every command: broken input 2, registry or cluster not reachable 3, access denied 4, not found 5.
- A refused registry is named as a refusal with the login command, and a corrupt download as that.
- A syntax or load error names file and line in `module vet`, `module eval` and `publish`.
- Instances are named by namespace and name, not by UUID.
- `apply` and `status` say when no controller is running.

SemVer: MINOR. Exit codes change; the upgrade note lists them.

## User stories

- As a script author, I want one exit code for one failure, so that I can act on it without reading text.
- As a new user, I want to read which file and line is wrong, or that I must log in, so that I know what to do next.

## Enhancement

None.

## Capabilities

### New Capabilities

- `failure-exit-codes`: the one table and the wording every command shares.

### Modified Capabilities

- `artifact-publishing`, `catalog-registry-check`, `controller-lifecycle`, `dependency-tidy`, `flag-conventions`, `inst-commands`, `instance-init`, `mod-vet`, `platform-check`, `platform-pull`, `published-module-resolution`: their exit codes follow the table.

## Impact

`internal/cmd`, `internal/cmdutil`, `internal/publish`, `internal/platform`, `internal/inventory`, `internal/kubernetes`, `internal/workflow` and `docs/site`. No flag is removed. JSON output only gains fields.
