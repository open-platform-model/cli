## Why

The Kubernetes libraries of the CLI move to v0.38.0, which need Go 1.27.5. Kubernetes 1.38.0 is out, and CI runs its cluster jobs on 1.37 only. The pinned golangci-lint refuses a Go 1.27 module, and the first release that lints it no longer takes a schema file for `config verify`.

## What Changes

- `go.mod` needs Go 1.27.5, and every workflow that sets up Go follows. A user who builds the CLI from source needs that version.
- The two cluster jobs run a second time on Kubernetes 1.38. The names of the existing checks stay.
- golangci-lint moves to v2.14.0. The configuration check uses the schema built into the linter, and the committed schema goes.

SemVer: patch. No command, flag or output changes.

## User stories

- As a user of a 1.38 cluster, I want the CLI tested against that version, so that I can trust it there.
- As a maintainer, I want a failure on the new version to name itself, so that it does not hide the result on the old one.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ci-workflow`: the unit tests follow the Go of `go.mod`; the configuration check needs no committed schema.
- `pr-workflow`: the integration job runs on both Kubernetes versions.
- `e2e-cluster-workflow`: the cluster suite runs on both Kubernetes versions.
- `kind-cluster-tasks`: a task creates the cluster on the second version.

## Impact

`go.mod`, `go.sum`, the workflows, `Taskfile.yml`, the lint configuration and its check, and the install page. The `library` pin does not move.
