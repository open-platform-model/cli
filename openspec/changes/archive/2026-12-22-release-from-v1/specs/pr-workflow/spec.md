## MODIFIED Requirements

### Requirement: Six independent jobs run on every pull request
The PR workflow SHALL run the jobs `lint`, `unit`, `template-gates`, `fixtures`, `integration` and `e2e` with no `needs` dependency between them, triggered by `pull_request` targeting `main` or `v1` and by `workflow_dispatch`. A `concurrency` group keyed on workflow and ref with `cancel-in-progress` SHALL cancel a superseded run.

#### Scenario: All six jobs start in parallel
- **WHEN** a pull request is opened or synchronized
- **THEN** all six jobs start simultaneously and each exits zero when its checks pass

#### Scenario: Any job failing marks the PR failed
- **WHEN** any job exits non-zero
- **THEN** the pull request is marked failed and the failing job is identified

#### Scenario: A newer push cancels the running workflow
- **WHEN** a second push to the pull request arrives while the workflow is running
- **THEN** the earlier run is cancelled and only the newest push is checked

## ADDED Requirements

### Requirement: The lint job checks the release line of the base branch

On a pull request, the `lint` job SHALL run `.github/scripts/release-line.sh check` with the base branch, passed through `env`, after the cascade wiring step. It SHALL also run `.github/scripts/release-line-test.sh`.

#### Scenario: A release pull request of the wrong major
- **WHEN** a pull request into `v1` sets an untagged `2.0.0` in `.release-please-manifest.json`
- **THEN** the `lint` job fails and names the version
