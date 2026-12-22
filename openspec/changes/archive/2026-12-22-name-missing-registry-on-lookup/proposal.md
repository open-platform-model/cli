## Why

With no registry configured, CUE asks its central registry, which serves nothing under `opmodel.dev`. Commands reported that answer as a fact about the artifact: `opm controller install` said the catalog has no published release and offered `--catalog-prerelease` and `--skip-platform`. Neither is a fix (open-platform-model/cli issue 445).

## What Changes

- With no registry configured, a lookup that the central registry serves nothing for says that no registry is configured and how to set one. It exits 2.
- Affected commands: `controller install`, `module build` and `module apply` of a published module, `instance init`, `module init` and `catalog registry check`.
- Nothing changes when a registry is configured, or for a command that needs none.

SemVer: PATCH.

## User stories

- As a new user, I want install to tell me that no registry is set, so that I fix the cause and not the Platform flags.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cmdutil`: a lookup with no registry configured names the missing configuration.
- `catalog-registry-check`: exit 5 applies only when a registry is configured.

## Impact

`internal/cmdutil`, the refusals of `internal/modref`, `internal/platform` and `internal/scaffold`, and the command packages that call them.
