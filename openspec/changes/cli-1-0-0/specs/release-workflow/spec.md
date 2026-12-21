## REMOVED Requirements

### Requirement: On a push the release-please job runs first as the opm-release-please App

**Reason**: The requirement says that the package releases on a `beta` prerelease line, and its scenario "Releases without a release-as key stay on the beta line" expects the next `-beta.N` version. From `1.0.0` the package releases on the stable line (`prerelease: false`), so that scenario name cannot stay true. A MODIFIED delta cannot drop or rename a scenario.

**Migration**: The requirement "On a push the release-please job runs first as the opm-release-please App on the stable line" takes its place. It keeps the scenario "Release-please on a push without a merged release PR" word for word. The new requirement "Without a release-as key the version follows SemVer on the stable line" holds the scenarios of the stable line.

## ADDED Requirements

### Requirement: On a push the release-please job runs first as the opm-release-please App on the stable line

On a push, the `release-please` job SHALL run first, authenticated as the opm-release-please App with no `GITHUB_TOKEN` fallback, driven by `release-please-config.json` and `.release-please-manifest.json`: a Go package named `opm` on a `v`-prefixed stable version line (`prerelease: false` on the package `.`) with `CHANGELOG.md` as the changelog. Source: enhancement 0021 ("Release tags are immutable").

#### Scenario: Release-please on a push without a merged release PR
- **WHEN** a commit that is not a release PR merge lands on main
- **THEN** release-please updates or opens the release PR and the goreleaser and publish-templates jobs are skipped

### Requirement: Without a release-as key the version follows SemVer on the stable line

Without a `release-as` key, a `feat` SHALL raise the minor, a `!` in the title SHALL raise the major, and a `fix` or another releasing type SHALL raise the patch. No proposed version SHALL carry a `-beta.N` suffix. Up to `v1.0.0` the package released on the `1.0.0-beta.N` line; the first release after that line is `1.0.0`.

#### Scenario: The first release after the beta line is 1.0.0
- **WHEN** the manifest holds `1.0.0-beta.19`, `release-please-config.json` carries no `release-as` key, and a releasable commit of any releasing type lands on main
- **THEN** release-please proposes `1.0.0`

#### Scenario: A fix raises the patch
- **WHEN** the manifest holds `1.0.0`, `release-please-config.json` carries no `release-as` key, and a `fix(...)` commit lands on main
- **THEN** release-please proposes `1.0.1`

#### Scenario: A feature raises the minor
- **WHEN** the manifest holds `1.0.1`, `release-please-config.json` carries no `release-as` key, and a `feat(...)` commit lands on main
- **THEN** release-please proposes `1.1.0`

## MODIFIED Requirements

### Requirement: A breaking change is marked by a bang in the pull request title or the one commit subject

A breaking change SHALL be marked by `!` in the pull request title (`feat!:`, `fix(deps)!:`), which is the squash commit title once `squash_merge_commit_title` is `PR_TITLE`. Until that owner setting lands, a one-commit pull request squashes under its commit subject, so that subject SHALL carry the same `!`. On the stable line a breaking change raises the major. Source: workspace RELEASING.md, section "Owner settings" (owner decision 2026-10-02).

#### Scenario: Breaking change marked in the title
- **WHEN** a pull request titled `feat!: ...` squash-merges to main while the manifest holds `1.2.3`
- **THEN** release-please lists it under breaking changes and proposes `2.0.0`
