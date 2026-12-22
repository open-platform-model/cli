## ADDED Requirements

### Requirement: The release workflow triggers on push to main or v1 and on manual dispatch with a tag

The release workflow SHALL trigger on `push` to `main` and to `v1`, and on `workflow_dispatch` with one required `tag` input, and never on a tag push. It SHALL name `v1` as a branch and use no branch pattern. Source: enhancement 0021 ("Release tags are immutable").

#### Scenario: Triggers of the release workflow
- **WHEN** the release workflow is configured
- **THEN** it SHALL trigger on `push` to `main` and `v1` and on `workflow_dispatch` with one required `tag` input, and never on a tag push

### Requirement: A release line job refuses a version the branch may not release

On a push, `release.yml` SHALL run a `release-line` job before release-please, with `contents: read` and no Environment, that runs `.github/scripts/release-line.sh check` with the branch of the run. The `release-please` job SHALL need it. A branch `v<major>` SHALL release versions of its major only, and any other branch SHALL release no major that a branch `v<major>` holds.

#### Scenario: v1 refuses the next major
- **WHEN** a push to `v1` carries an untagged `2.0.0` in `.release-please-manifest.json`
- **THEN** the `release-line` job fails, release-please is skipped and no tag is made

#### Scenario: main refuses a major that has a branch
- **WHEN** the branch `v1` exists and a push to `main` carries an untagged `1.0.1` in the manifest
- **THEN** the `release-line` job fails and no tag is made

#### Scenario: main proposes a version that v1 released
- **WHEN** `v1.0.1` is tagged on `v1` and a push to `main` carries `1.0.1` in the manifest
- **THEN** the `release-line` job fails, because the tag is not in the history of `main`

### Requirement: release-please works on the branch of the run

The release-please step SHALL set `target-branch` to the branch of the run, with the same configuration and manifest files on `main` and `v1`.

#### Scenario: A push to v1
- **WHEN** a releasable commit lands on `v1`
- **THEN** release-please opens or updates a release PR with base `v1`

### Requirement: latest goes only to the highest final version

The `goreleaser` job SHALL take the answer of `.github/scripts/release-line.sh latest <tag>` and pass it to goreleaser as `RELEASE_LATEST`. GitHub's Latest mark (`release.make_latest`) and the image tag `latest` SHALL follow it. The major image tag SHALL go to every stable release of its major.

#### Scenario: A patch of an older major
- **WHEN** `v2.0.0` is tagged and `v1.0.2` is released from `v1`
- **THEN** the image gets the tags `1.0.2` and `v1` and not `latest`, and the GitHub Release is not marked Latest

#### Scenario: A patch while the next major is a pre-release
- **WHEN** the highest tags are `v2.0.0-beta.1` and `v1.0.0`, and `v1.0.1` is released
- **THEN** `1.0.1` gets `latest` and GitHub's Latest mark

### Requirement: The notify job runs only after goreleaser succeeded, on main or v1, unless notifying is switched off

The `notify-downstream` job SHALL run only when goreleaser succeeded, the run's ref is `main` or `v1`, and the repository variable `CASCADE_NOTIFY` is not `off`. Source: workspace RELEASING.md, sections "Notify after publish" and "Stop switches"; Phase 3 wiring contract (version 3.1) §4.5 and §4.6.

#### Scenario: A release left a draft notifies nothing
- **WHEN** publish-templates fails, so goreleaser fails and the release stays a draft
- **THEN** the notify job does not run

#### Scenario: Manual run from another branch does not notify
- **WHEN** the workflow is run by hand from a branch other than `main` and `v1`
- **THEN** the notify job is skipped

#### Scenario: A push without a release does not notify
- **WHEN** a push to `main` or `v1` cuts no release
- **THEN** goreleaser and the notify job do not run

#### Scenario: Notify switched off
- **WHEN** the repository variable `CASCADE_NOTIFY` is `off` and a release is published
- **THEN** the notify job is skipped and no dispatch is sent

### Requirement: The release Environment is declared by the release-please job alone, on pushes to main or v1

The `release-please` job SHALL declare `environment: release`, the Environment whose deployment branch policy allows `main` and `v1` only, and SHALL run only when the event is a `push` and the ref is `refs/heads/main` or `refs/heads/v1`. No other job SHALL declare the `release` Environment. Source: owner decision 29 (2026-10-04); security pass finding GOV-2.

#### Scenario: A push to main mints the token inside the Environment

- **WHEN** a commit lands on `main` or `v1`
- **THEN** the release-please job runs as a deployment to the `release` Environment and mints the App token there

## REMOVED Requirements

### Requirement: The release workflow triggers on push to main and on manual dispatch with a tag
**Reason**: The workflow also releases from `v1`.
**Migration**: "The release workflow triggers on push to main or v1 and on manual dispatch with a tag".

### Requirement: The notify job runs only after goreleaser succeeded, on main, unless notifying is switched off
**Reason**: A release on `v1` notifies too.
**Migration**: "The notify job runs only after goreleaser succeeded, on main or v1, unless notifying is switched off".

### Requirement: The release Environment is declared by the release-please job alone, on pushes to main
**Reason**: release-please also runs on `v1`.
**Migration**: "The release Environment is declared by the release-please job alone, on pushes to main or v1".
