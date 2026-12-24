## MODIFIED Requirements

### Requirement: The job installs kind, creates the `opm-dev` cluster with `task cluster:create` and prepares it with `task cluster:controller`

When the job applies, it SHALL install kind as `pr.yml`'s `integration` job does, create the `opm-dev` cluster with `task cluster:create`, or on the second Kubernetes version with `task cluster:create:next`, and prepare it with `task cluster:controller`: the controller module the CLI pins (no `--version`), `hack/kind-platform.yaml`, `hack/kind-controller-rbac.yaml`, and a wait for a Ready Platform.

#### Scenario: The pinned controller module is what runs

- **WHEN** the job has prepared the cluster
- **THEN** the ModuleInstance `opm-controller` in `opm-system` records the `PinnedModuleVersion` of the pull request's head commit, and the controller Deployment runs the controller release `PinnedControllerVersion` names

#### Scenario: Stalled Platform fails the preparation

- **WHEN** the pinned controller cannot build the cluster Platform
- **THEN** the job fails in the preparation step, before the suite starts, naming the Platform's stall reason

### Requirement: The workflow runs one job named `E2E (kind, embedded operator)` on pull requests targeting `main` or `v1` and on `workflow_dispatch`

The workflow SHALL run one job on `pull_request` targeting `main` or `v1` (types `opened`, `synchronize`, `reopened`, `labeled`, `unlabeled`) and on `workflow_dispatch`, once for each tested Kubernetes version, with `fail-fast` off. The run on the pinned node image SHALL report `E2E (kind, embedded operator)`, the name the `main` ruleset requires. The other SHALL report `E2E (kind, embedded operator, Kubernetes 1.38)`.

#### Scenario: The job is named and triggered as the ruleset requires

- **WHEN** a pull request targeting `main` or `v1` is opened, synchronized, reopened, labeled or unlabeled, or the workflow is started by `workflow_dispatch`
- **THEN** the workflow runs one job, which reports the checks `E2E (kind, embedded operator)` and `E2E (kind, embedded operator, Kubernetes 1.38)`
