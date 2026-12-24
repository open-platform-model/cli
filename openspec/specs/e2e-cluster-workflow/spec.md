## Purpose

`.github/workflows/e2e-cluster.yml` runs the cluster-backed e2e suite in CI against the controller module the CLI pins, so a change that breaks the CLI-to-controller path, or an upstream publish that breaks the pinned controller module, fails a pull request instead of reaching a release.

## Requirements

### Requirement: The job always reports a result

The workflow SHALL NOT use a workflow-level path or branch filter beyond the base branches `main` and `v1`, and the job SHALL NOT be skipped through a job-level condition. When the job does not apply, it SHALL finish successfully within its first steps and SHALL print which conditions it checked and that none held. This keeps the check reporting on every pull request, so it can be made a required status check without leaving unrelated pull requests pending.

#### Scenario: Not applicable passes quickly

- **WHEN** the job does not apply
- **THEN** it exits zero without installing kind, and its log names the head branch, the labels and the reason it did not apply

#### Scenario: Required check never pending

- **WHEN** the check is required by a ruleset and a pull request touches none of the listed paths
- **THEN** the check reports success for that pull request's head commit

### Requirement: The job applies on `workflow_dispatch`, on `release-please--` and `deps/cascade` head branches and on the `deps-cascade` label

The job SHALL do the cluster-backed work (it *applies*) when at least one of these holds:
- the run was started by `workflow_dispatch`;
- the pull request's head branch starts with `release-please--`;
- the pull request's head branch is the cascade branch `deps/cascade`;
- the pull request currently carries the label `deps-cascade`;

#### Scenario: Release pull request applies

- **WHEN** release-please opens or updates a pull request from the branch `release-please--branches--main--components--opm`
- **THEN** the job runs the cluster-backed suite even if no listed path changed

#### Scenario: Label added after opening

- **WHEN** a pull request that changes no listed path is opened, and the `deps-cascade` label is added afterwards
- **THEN** the `labeled` event starts a new run, which applies and runs the suite

#### Scenario: Cascade branch applies without its label

- **WHEN** the `deps-cascade` label is removed from a pull request whose head branch is `deps/cascade`
- **THEN** the `unlabeled` event starts a new run, which still applies and runs the suite

### Requirement: The job applies when a pull request changes a file under `internal/controller/`, `internal/cmd/controller/`, `templates/` or `hack/platform/`

The job SHALL do the cluster-backed work (it *applies*) when at least one of these holds:
- the pull request changes a file under `internal/controller/`, `internal/cmd/controller/`, `templates/` or `hack/platform/`;

#### Scenario: Controller pin bump applies

- **WHEN** a pull request changes `internal/controller/pin.go`
- **THEN** the job boots a cluster, installs the pinned controller module and runs the e2e suite

#### Scenario: Controller command change applies

- **WHEN** a pull request changes only `internal/cmd/controller/install.go`
- **THEN** the job applies, because `task cluster:controller` runs that command and the lifecycle test exercises it

#### Scenario: Unrelated pull request

- **WHEN** a pull request changes only `internal/cmd/mod/` files and carries no `deps-cascade` label
- **THEN** the job does not create a cluster

### Requirement: The job applies when a pull request changes the workflow file, its decision script, `Taskfile.yml` or `hack/fixtures.sh`

The job SHALL do the cluster-backed work (it *applies*) when at least one of these holds:
- the pull request changes one of the job's own inputs: the workflow file itself, its decision script `.github/scripts/e2e-cluster-applies.sh`, `Taskfile.yml` (which defines `cluster:create` and `cluster:controller`), `hack/fixtures.sh` (which seeds the registry).

#### Scenario: Change to the preparation task applies

- **WHEN** a pull request changes only `Taskfile.yml`
- **THEN** the job applies, so a change that breaks `task cluster:controller` fails on that pull request rather than on the next release pull request

### Requirement: The job applies when a pull request changes `hack/kind-config.yaml`, `hack/kind-platform.yaml`, `hack/kind-controller-rbac.yaml` or `hack/opm-config.cue`

The job SHALL do the cluster-backed work (it *applies*) when at least one of these holds:
- the pull request changes one of the job's own inputs: `hack/kind-config.yaml`, `hack/kind-platform.yaml`, `hack/kind-controller-rbac.yaml`, `hack/opm-config.cue`.

#### Scenario: Change to a kind file applies

- **WHEN** a pull request changes only `hack/kind-config.yaml`
- **THEN** the job applies

### Requirement: The job applies when a pull request changes a Go file directly under `tests/e2e/` or anything under `tests/e2e/testdata/controller-owned/`

The job SHALL do the cluster-backed work (it *applies*) when at least one of these holds:
- the pull request changes one of the job's own inputs: any Go file directly under `tests/e2e/` (the cluster-backed tests and the suite's shared helpers such as `TestMain` and `runOPMWithEnv`), or anything under `tests/e2e/testdata/controller-owned/`.

#### Scenario: Change to a Go file under tests/e2e applies

- **WHEN** a pull request changes any Go file directly under `tests/e2e/`
- **THEN** the job applies

### Requirement: The decision to apply is computed from the pull request's state, never from the triggering event alone

The job *applies*: The decision SHALL be computed from the pull request's state when the job runs (its head branch, its current labels and its full list of changed files), never from the triggering event alone, so runs for the same head commit, head branch and labels always reach the same decision.

#### Scenario: Unrelated label does not change the outcome

- **WHEN** an unrelated label is added to a pull request
- **THEN** the new run reaches the same decision as the previous run for that head commit

### Requirement: A pull request that is no longer open does not apply

A pull request that is no longer open (read live: closed or merged) SHALL NOT apply, whatever else holds, so the label changes release-please makes after a release pull request merges start no cluster run.

#### Scenario: Merged release pull request does not apply

- **WHEN** release-please swaps the labels of a release pull request after it merged, and the `labeled` and `unlabeled` events start runs
- **THEN** each run reports "not applicable: pull request is closed" and creates no cluster

### Requirement: The suite runs `go test ./tests/e2e/... -v` with the cluster required and the tools the cluster tests probe for present

When the job applies, it SHALL run `go test ./tests/e2e/... -v` with the same `-timeout` as `task test:e2e`, with `OPM_E2E_REQUIRE_CLUSTER=1` set, and with the tools the cluster tests probe for present on the runner (`kubectl`, `task`, `crane`), so that every cluster-backed test runs and none takes a fallback path meant for a developer machine.

#### Scenario: A cluster test cannot skip

- **WHEN** the cluster is unreachable when the suite starts
- **THEN** the cluster-backed tests fail rather than skip, and the job fails

#### Scenario: Lifecycle test takes the full-rollout path

- **WHEN** the controller lifecycle test checks whether the pinned image is pullable
- **THEN** `crane` is present, the image is reported pullable, and the test asserts a completed rollout

### Requirement: A controller-owned test that fails logs its ModuleInstance, the cluster Platform and the controller's logs before its cleanup deletes the evidence

When a controller-owned test fails, the test itself SHALL log, before its cleanup deletes the evidence, the test's ModuleInstance with its status, the cluster Platform with its status and the controller's logs. Later tests (the controller lifecycle test tears the controller, CRDs and every ModuleInstance down and reinstalls) leave nothing of that state for a step after the suite.

#### Scenario: Failure leaves diagnostics

- **WHEN** a controller-owned test fails because the controller did not reconcile
- **THEN** that test's output contains the controller's logs and the status of the Platform and of the test's ModuleInstance as they were when it failed, and its failure message names the ModuleInstance's `Ready` condition

### Requirement: When a controller-owned test fails, a test that times out waiting for the controller to reconcile names the ModuleInstance's `Ready` condition in its failure message

When a controller-owned test fails, a test that times out waiting for the controller to reconcile SHALL name the ModuleInstance's `Ready` condition in its failure message.

#### Scenario: A reconcile timeout names the Ready condition

- **WHEN** a controller-owned test fails and a test times out waiting for the controller to reconcile
- **THEN** its failure message names the ModuleInstance's `Ready` condition

### Requirement: After any failed step the job prints the controller's logs, the cluster Platform, every ModuleInstance and recent cluster events

After any failed step, including a preparation step before the suite starts, the job SHALL also print the controller's logs, the cluster Platform and every ModuleInstance with their status, and recent cluster events.

#### Scenario: Preparation failure leaves diagnostics

- **WHEN** `task cluster:controller` fails before the suite starts
- **THEN** the job's diagnostics step prints the controller's logs, the cluster Platform, every ModuleInstance and recent events

### Requirement: The job installs kind, creates the `opm-dev` cluster with `task cluster:create` and prepares it with `task cluster:controller`

When the job applies, it SHALL install kind as `pr.yml`'s `integration` job does, create the `opm-dev` cluster with `task cluster:create`, or on the second Kubernetes version with `task cluster:create:next`, and prepare it with `task cluster:controller`: the controller module the CLI pins (no `--version`), `hack/kind-platform.yaml`, `hack/kind-controller-rbac.yaml`, and a wait for a Ready Platform.

#### Scenario: The pinned controller module is what runs

- **WHEN** the job has prepared the cluster
- **THEN** the ModuleInstance `opm-controller` in `opm-system` records the `PinnedModuleVersion` of the pull request's head commit, and the controller Deployment runs the controller release `PinnedControllerVersion` names

#### Scenario: Stalled Platform fails the preparation

- **WHEN** the pinned controller cannot build the cluster Platform
- **THEN** the job fails in the preparation step, before the suite starts, naming the Platform's stall reason

### Requirement: The job does not restate the kind installation, cluster creation and controller preparation steps in the workflow

The job SHALL NOT restate those steps in the workflow. (Requirement: The job installs kind, creates the `opm-dev` cluster with `task cluster:create` and prepares it with `task cluster:controller`)

#### Scenario: The preparation steps are not restated

- **WHEN** the job applies
- **THEN** it does not restate in the workflow the steps that install kind, create the `opm-dev` cluster with `task cluster:create` and prepare it with `task cluster:controller`

### Requirement: The job runs a registry container seeded with `hack/fixtures.sh seed` from which the CLI and the controller resolve `testing.opmodel.dev`

The job SHALL run a registry container seeded from the tree with `hack/fixtures.sh seed`, joined to kind's docker network. The CLI on the runner SHALL resolve `testing.opmodel.dev` from it on `localhost:5000`, and the controller SHALL resolve `testing.opmodel.dev` from it through `KIND_CUE_REGISTRY` on its in-cluster address, set as a value of the controller's instance. Core, the catalogs and the controller module SHALL resolve from GHCR on both sides.

#### Scenario: Bumped fixture before it is published

- **WHEN** a pull request bumps the fixture `tests/e2e/testdata/controller-owned` pins to a version GHCR does not hold yet
- **THEN** the controller resolves that fixture from the job's registry and the controller-owned tests run against it

### Requirement: The workflow runs one job named `E2E (kind, embedded operator)` on pull requests targeting `main` or `v1` and on `workflow_dispatch`

The workflow SHALL run one job on `pull_request` targeting `main` or `v1` (types `opened`, `synchronize`, `reopened`, `labeled`, `unlabeled`) and on `workflow_dispatch`, once for each tested Kubernetes version, with `fail-fast` off. The run on the pinned node image SHALL report `E2E (kind, embedded operator)`, the name the `main` ruleset requires. The other SHALL report `E2E (kind, embedded operator, Kubernetes 1.38)`.

#### Scenario: The job is named and triggered as the ruleset requires

- **WHEN** a pull request targeting `main` or `v1` is opened, synchronized, reopened, labeled or unlabeled, or the workflow is started by `workflow_dispatch`
- **THEN** the workflow runs one job, which reports the checks `E2E (kind, embedded operator)` and `E2E (kind, embedded operator, Kubernetes 1.38)`
