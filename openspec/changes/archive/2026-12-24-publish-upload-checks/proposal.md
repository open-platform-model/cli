## Why

A publish uploads every file of the directory without saying which, so a `.env` file goes to a permanent tag unseen. A symbolic link is dropped from the upload although every local command follows it. A module can be published as a catalog. A version that no tag can name passes the dry run and fails at the push, after the identity file was changed.

## What Changes

- `opm module publish` and `opm catalog publish`, also with `--dry-run`, list every file of the upload with the total size.
- A publish refuses files that look like secrets, and the symbolic links that the artifact loads through. Other links are listed as left out.
- The module is judged from the files that are uploaded.
- A publish checks the artifact kind in both directions, and `opm catalog registry check` reports another kind.
- `version set`, `vet`, the dry run and the publish share one version rule.
- `--version` writes the identity file only after the push has succeeded.

SemVer: MINOR.

## User stories

- As a module author, I want to see what a publish uploads, so that no secret leaves my machine.
- As a consumer, I want a published module to hold what its author tested, so that it renders for me.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `artifact-publishing`: the upload is listed and checked, the kind and version are gated, a failed push writes nothing.
- `catalog-registry-check`: a build of another kind is a finding.

## Impact

`internal/publish`, `internal/cueedit`, `internal/cmdutil`. No flag or command changes.
