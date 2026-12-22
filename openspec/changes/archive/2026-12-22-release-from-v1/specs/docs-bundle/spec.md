## MODIFIED Requirements

### Requirement: Every cli release publishes its docs bundle

On `main`, `release.yml` SHALL run a `publish-docs` job that calls docs-kit's `publish.yml` with `project: cli`, `mode: release`, `setup-go: true` and the release's tag (the release-please tag, or the `tag` input on a manual run), only when `goreleaser` succeeded. On `v1`, where the publish workflow refuses to run, `release.yml` SHALL instead run a `dispatch-docs` job that starts `docs.yml` on `main` with `mode=release` and that tag, only when `goreleaser` succeeded.

#### Scenario: A published release publishes its bundle

- **WHEN** the release PR for `v1.0.0-beta.6` merges and `goreleaser` publishes the release
- **THEN** `publish-docs` publishes `ghcr.io/open-platform-model/docs/cli` for `1.0.0-beta.6`, its manifest carrying that tree's pins

#### Scenario: A release left a draft has no bundle

- **WHEN** `publish-templates` fails, so `goreleaser` refuses to build and the release stays a draft
- **THEN** `publish-docs` and `dispatch-docs` are skipped; the manual run that finishes the draft publishes the bundle

#### Scenario: A release on v1 starts the bundle on main

- **WHEN** `goreleaser` publishes `v1.0.1` in a run of `v1`
- **THEN** `publish-docs` is skipped and `dispatch-docs` starts `docs.yml` on `main` with `mode=release` and `tag=v1.0.1`
