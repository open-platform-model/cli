# workflow-security Specification

## Purpose
Repository-wide rules for GitHub Actions tokens and caches, so the repository's default token can be read-only and no publishing job trusts what another run wrote: explicit permissions in every workflow, no Actions cache in a publishing job, no write token on a pull-request event, and code owners for the release and CI paths.

## Requirements

### Requirement: Publishing jobs restore no Actions cache

A job that holds `packages: write` or `contents: write` and builds or publishes an artifact SHALL NOT restore or save a GitHub Actions cache: every `actions/setup-go` step in it SHALL set `cache: false`, and it SHALL use no `actions/cache` step and no `type=gha` build cache. This covers the goreleaser and publish-templates jobs of `release.yml` and the publish job of `publish-fixtures.yml`. Source: security pass finding CAS-R3.

#### Scenario: A main-ref run wrote a cache entry

- **WHEN** another run on `main` saved a Go cache entry under the key the release job would use
- **THEN** the release job does not restore it and downloads its modules from the module proxy

### Requirement: No write token on a pull-request event

A workflow triggered by `pull_request` SHALL NOT grant a write scope to a job that runs on that event. `labels.yml` SHALL run its pull-request dry run in a `check` job with `contents: read` and `issues: read`, and its sync in a `sync` job, with `issues: write`, that runs only on a push to `main`. Source: security pass supervisor plan, wave 1 item 4.

#### Scenario: A pull request edits the label file

- **WHEN** a pull request changes `.github/labels.yml`
- **THEN** only the `check` job runs, with a token that cannot change a label, and its dry run lists the changes

#### Scenario: The label file changes on main

- **WHEN** a change to `.github/labels.yml` lands on `main`
- **THEN** only the `sync` job runs and applies it

### Requirement: Code owners review the release and CI paths

`.github/CODEOWNERS` SHALL name the maintainers as owners of `/.github/`, `/.tasks/`, `/Taskfile*.yml`, `/release-please-config.json`, `/.release-please-manifest.json`, `/.cascade-frozen`, `/hack/` and `/.goreleaser.yml`, so that, with the `main` ruleset's code-owner review, a change to the workflows, the cascade task, the release configuration, or code a write-token job runs needs a maintainer's approval. Source: owner decision 28 (2026-10-04); security pass finding GOV-1.

#### Scenario: A pull request edits the cascade task

- **WHEN** a pull request changes `.tasks/cascade/cascade.sh`
- **THEN** GitHub requests a review from the code owners

### Requirement: Every workflow file declares `permissions` at workflow level and each job grants exactly the scopes its steps use

Every file under `.github/workflows/` SHALL declare `permissions` at workflow level, either `{}` or read-only scopes, and every job that needs more SHALL grant exactly the scopes its steps use, so the repository's default `GITHUB_TOKEN` can be read-only without breaking a job.

**Source**: owner decision 30 (2026-10-04); security pass finding GOV-3.

#### Scenario: The default token turns read-only

- **WHEN** the repository's default workflow permissions are set to read
- **THEN** every workflow runs with the scopes it declares, and no job loses a scope it uses

#### Scenario: A workflow without a permissions key

- **WHEN** a reviewer reads any workflow file
- **THEN** it has a top-level `permissions` key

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

### Requirement: The publish-templates job runs only from main or v1 and the fixture publish only from main

The publish-templates job of `release.yml` SHALL run only when `github.ref` is `refs/heads/main` or `refs/heads/v1`, and the publish job of `publish-fixtures.yml` only when it is `refs/heads/main`, also on `workflow_dispatch`, so a dispatch from another branch cannot publish with `packages: write`.

**Source**: security pass review of cli PR 306.

#### Scenario: A manual release run from a branch

- **WHEN** a maintainer dispatches `release.yml` from a branch other than `main` and `v1` with a draft's tag
- **THEN** publish-templates is skipped, and goreleaser keeps the release a draft because the templates did not publish
