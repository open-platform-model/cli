## ADDED Requirements

### Requirement: No other job declares the cascade Environment, release.yml sets no workflow-level env key and the Environment deploys from main and v1 only

No other job in the repository SHALL declare `environment: cascade`, and `release.yml` SHALL set no workflow-level `env` key, because workflow-level env reaches the notify action's steps. The `cascade` Environment deploys from `main` and `v1` only. (Requirement: Only the caller-owned cascade jobs read the App key with a fixed job shape)

**Source**: workspace RELEASING.md, sections "Notify after publish" and "Two-job split"; owner decision 5; Phase 3 wiring contract (version 3.1) §2.2 and §10.1 item 9.

#### Scenario: A branch run cannot reach the key
- **WHEN** a workflow run from a branch other than `main` and `v1` reaches a job that declares the `cascade` Environment
- **THEN** the Environment's branch policy refuses the job before any step runs and no App token is minted

#### Scenario: Only the key-holding jobs declare the cascade Environment
- **WHEN** a job of the repository declares `environment: cascade`
- **THEN** that job is the `notify-downstream` job of `release.yml` or the `publish` job of `deps-cascade.yml`

## REMOVED Requirements

### Requirement: No other job declares the cascade Environment, release.yml sets no workflow-level env key and the Environment deploys from main only
**Reason**: A release on `v1` notifies the downstream repos.
**Migration**: "No other job declares the cascade Environment, release.yml sets no workflow-level env key and the Environment deploys from main and v1 only".
