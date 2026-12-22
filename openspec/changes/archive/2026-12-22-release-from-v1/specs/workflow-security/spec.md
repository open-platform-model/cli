## MODIFIED Requirements

### Requirement: `release.yml` declares `permissions: {}` and grants each job the scopes it lists

`release.yml` SHALL declare `permissions: {}` at workflow level, and its jobs SHALL grant: release-line `contents: read`; release-please none; goreleaser `contents: write` and `packages: write`; publish-templates `contents: read` and `packages: write`; publish-docs `contents: read`, `packages: write` and `id-token: write`; dispatch-docs `actions: write`; notify-downstream `contents: read`.

**Source**: owner decision 30 (2026-10-04); security pass finding GOV-3.

#### Scenario: A release job holds only its listed scopes

- **WHEN** a reviewer reads the `permissions` of `release.yml`
- **THEN** the workflow level SHALL be `permissions: {}` and its jobs SHALL grant: release-line `contents: read`; release-please none; goreleaser `contents: write` and `packages: write`; publish-templates `contents: read` and `packages: write`; publish-docs `contents: read`, `packages: write` and `id-token: write`; dispatch-docs `actions: write`; notify-downstream `contents: read`

### Requirement: publish-templates and goreleaser check out the release tag as `refs/tags/<tag>`

publish-templates and goreleaser SHALL check out the release tag as `refs/tags/<tag>`, so a branch name in the `tag` input fails the checkout. These guards stop a mistaken or bot-branch dispatch; a person with write access can still change the workflow on a branch, which code-owner review and the `release` Environment address.
(Requirement: The publish-templates job runs only from main or v1 and the fixture publish only from main)

**Source**: security pass review of cli PR 306.

#### Scenario: A branch name as the tag input

- **WHEN** `release.yml` is dispatched from `main` with `tag` set to `deps/cascade`
- **THEN** the publish-templates checkout of `refs/tags/deps/cascade` fails and nothing is published

## ADDED Requirements

### Requirement: The publish-templates job runs only from main or v1 and the fixture publish only from main

The publish-templates job of `release.yml` SHALL run only when `github.ref` is `refs/heads/main` or `refs/heads/v1`, and the publish job of `publish-fixtures.yml` only when it is `refs/heads/main`, also on `workflow_dispatch`, so a dispatch from another branch cannot publish with `packages: write`.

**Source**: security pass review of cli PR 306.

#### Scenario: A manual release run from a branch

- **WHEN** a maintainer dispatches `release.yml` from a branch other than `main` and `v1` with a draft's tag
- **THEN** publish-templates is skipped, and goreleaser keeps the release a draft because the templates did not publish

## REMOVED Requirements

### Requirement: The publish-templates job and the publish job of `publish-fixtures.yml` run only from main
**Reason**: Templates also publish from a release on `v1`.
**Migration**: "The publish-templates job runs only from main or v1 and the fixture publish only from main".
