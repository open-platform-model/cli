# Spec Delta

## ADDED Requirements

### Requirement: The workflow scanner runs in both Lint jobs and a finding fails it
`task workflows:scan` SHALL scan the workflows and the Dependabot config of a tree with the workflow scanner, offline, and SHALL fail on any finding. The `lint` job of `pr.yml` SHALL run the tests of the scanner config and then the scan of the repository. The `lint` job of `ci.yml` SHALL run the scan of the repository. `task check` SHALL run the tests and the scan.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: An action pinned by a tag is refused

- **WHEN** `task workflows:scan` scans a tree whose workflow uses `actions/checkout` at a tag
- **THEN** the task fails, and its output names the audit `unpinned-uses` and the workflow file

#### Scenario: A dangerous trigger is refused

- **WHEN** `task workflows:scan` scans a tree whose workflow, in a file not named `cascade-gates.yml`, runs on `pull_request_target`
- **THEN** the task fails, and its output names the audit `dangerous-triggers` and the workflow file

#### Scenario: The repository has no finding

- **WHEN** `task workflows:scan` scans the repository
- **THEN** the task passes

#### Scenario: The pull request Lint job installs the scanner and runs the scanner tests

- **WHEN** the `lint` job of `.github/workflows/pr.yml` is read
- **THEN** after the step "Verify the docs-kit pins agree" it holds a step that runs `task workflows:scan:install` and, after that step, a step that runs `task workflows:scan:test`

#### Scenario: The pull request Lint job scans the repository

- **WHEN** the `lint` job of `.github/workflows/pr.yml` is read
- **THEN** after the step that runs `task workflows:scan:test` it holds a step that runs `task workflows:scan`

#### Scenario: The push Lint job installs the scanner and scans the repository

- **WHEN** the `lint` job of `.github/workflows/ci.yml` is read
- **THEN** it holds a step that runs `task workflows:scan:install` and, after that step, a step that runs `task workflows:scan`

#### Scenario: The check task runs the scanner tests and the scan

- **WHEN** the `check` task of `Taskfile.yml` is read
- **THEN** it runs the tasks `workflows:scan:test` and `workflows:scan`

### Requirement: The workflow scanner is pinned in Taskfile.yml and checked before it runs
`Taskfile.yml` SHALL hold the one pin of the workflow scanner: its exact version, and the sha256 of its release archive for linux amd64. `task workflows:scan:install` SHALL download that archive and SHALL refuse it, before it extracts anything, when its sha256 differs from the pin. `task workflows:scan` SHALL refuse to scan when the scanner on `PATH` is not the pinned version.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: The downloaded archive matches the pin

- **WHEN** `task workflows:scan:install` gets an archive whose sha256 equals the pin
- **THEN** the task passes, and the target folder holds the scanner binary

#### Scenario: The downloaded archive does not match the pin

- **WHEN** `task workflows:scan:install` gets an archive whose sha256 differs from the pin
- **THEN** the task fails, and the target folder holds no scanner binary

#### Scenario: The scanner on PATH is another version

- **WHEN** `task workflows:scan` runs and the scanner on `PATH` reports another version than the pin
- **THEN** the task fails before it scans, and its message names `task workflows:scan:install`

### Requirement: Every scanner exception stands in one config file with its reason
`.github/zizmor.yml` SHALL hold every exception of the workflow scanner, each with its reason in a comment, and no workflow SHALL carry an ignore comment of the scanner. It SHALL hold exactly two: a `uses:` of `open-platform-model/docs-kit` may name a ref that is not a commit SHA, and `cascade-gates.yml` may run on `pull_request_target`.
**Source**: the owner's decision of 2026-12-11 on the docs-kit pin; the requirement on `cascade-gates.yml` in `release-cascade-wiring`.

#### Scenario: The docs-kit workflow at a release tag is accepted

- **WHEN** `task workflows:scan` scans a tree whose workflow calls `open-platform-model/docs-kit/.github/workflows/publish.yml` at a release tag
- **THEN** the task passes

#### Scenario: The cascade gates trigger is accepted

- **WHEN** `task workflows:scan` scans a tree whose workflow file `cascade-gates.yml` runs on `pull_request_target`
- **THEN** the task passes

#### Scenario: The config holds no other exception

- **WHEN** `.github/zizmor.yml` is read
- **THEN** its rules are the pin policy `ref-pin` for `open-platform-model/docs-kit/*` and the ignore of `dangerous-triggers` for `cascade-gates.yml`, and nothing else

#### Scenario: No workflow carries an ignore comment

- **WHEN** the files under `.github/workflows/` are searched for `zizmor: ignore`
- **THEN** no line matches

### Requirement: No checkout stores its credential
Every step of a workflow that uses `actions/checkout` SHALL set `persist-credentials: false`, so that the token of the job is not left in the git config for the later steps. A step that needs a token after the checkout SHALL get it through `env:` or through an input of its action.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: A checkout that stores its credential is refused

- **WHEN** `task workflows:scan` scans a tree whose workflow uses `actions/checkout` with no `persist-credentials: false`
- **THEN** the task fails, and its output names the audit `artipacked` and the workflow file

#### Scenario: No checkout of the repository stores its credential

- **WHEN** `task workflows:scan` scans the repository
- **THEN** its output names no finding of the audit `artipacked`

### Requirement: No run step expands a secret or the actor name in its script text
A `run:` step of a workflow SHALL NOT hold an expression of the `secrets` context or of `github.actor` in its script text. The registry logins of `release.yml` and `publish-fixtures.yml` SHALL take the token and the user name from `env:`.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: The actor name in script text is refused

- **WHEN** `task workflows:scan` scans a tree whose workflow has a `run:` step with `${{ github.actor }}` in its script text
- **THEN** the task fails, and its output names the audit `template-injection` and the workflow file

#### Scenario: No run step of the repository expands a secret or the actor name

- **WHEN** the script text of every `run:` step under `.github/workflows/` is read
- **THEN** none holds an expression that names the `secrets` context or `github.actor`

### Requirement: The release App token is limited to this repository and to two permissions
The step of `release.yml` that mints the release App token SHALL name the owner of this repository, SHALL name this repository as its only repository, and SHALL ask for `contents: write` and `pull-requests: write` and for no other permission.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: An App token with no permission named is refused

- **WHEN** `task workflows:scan` scans a tree whose workflow mints a GitHub App token with no `permission-*` input
- **THEN** the task fails, and its output names the audit `github-app` and the workflow file

#### Scenario: The token step names one repository and two permissions

- **WHEN** the step of the `release-please` job of `.github/workflows/release.yml` that uses `actions/create-github-app-token` is read
- **THEN** its inputs hold `owner: ${{ github.repository_owner }}`, `repositories: ${{ github.event.repository.name }}`, `permission-contents: write` and `permission-pull-requests: write`, and no other `permission-*` input

### Requirement: The pull request title check runs on pull_request
`.github/workflows/pr-title.yml` SHALL run on `pull_request` with the types `opened`, `edited`, `reopened` and `synchronize`, SHALL have no other trigger, and SHALL hold only the grant `pull-requests: read`. It SHALL check out no code.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: The title check has one trigger

- **WHEN** `.github/workflows/pr-title.yml` is read
- **THEN** its only trigger is `pull_request` with the types `opened`, `edited`, `reopened` and `synchronize`, its only grant is `pull-requests: read`, and no step of it is a checkout

### Requirement: CI installs the OpenSpec CLI from a committed lockfile
`.github/openspec/` SHALL hold a `package.json` whose one dependency is `@fission-ai/openspec` at an exact version, and the `package-lock.json` of it. The `openspec` jobs of `ci.yml` and `pr.yml` SHALL install the OpenSpec CLI with `npm ci --ignore-scripts` from that folder and with no other npm command. `task openspec:install` SHALL install the version that the `package.json` names and SHALL hold no version of its own.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: A package installed outside a lockfile is refused

- **WHEN** `task workflows:scan` scans a tree whose workflow has a `run:` step with `npm install -g` of a package
- **THEN** the task fails, and its output names the audit `adhoc-packages` and the workflow file

#### Scenario: The package file names one exact version and the lockfile agrees

- **WHEN** `.github/openspec/package.json` and `.github/openspec/package-lock.json` are read
- **THEN** the package file holds `@fission-ai/openspec` as its only dependency, at an exact version with no range sign, and the lockfile holds that package at the same version

#### Scenario: The OpenSpec jobs install from the lockfile

- **WHEN** the `openspec` jobs of `.github/workflows/ci.yml` and `.github/workflows/pr.yml` are read
- **THEN** each holds a step that runs `npm ci --ignore-scripts --prefix .github/openspec`, and no step of either runs `npm install`

#### Scenario: The install task reads the version from the package file

- **WHEN** the `openspec:install` task of `Taskfile.yml` is read
- **THEN** its command names `.github/openspec/package.json` and holds no version number
