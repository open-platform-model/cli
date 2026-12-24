## Purpose

Taskfile tasks for managing the lifecycle of a local kind (Kubernetes in Docker) cluster used for development and testing.

## Requirements

### Requirement: Cluster deletion task

The Taskfile SHALL provide a `cluster:delete` task that destroys the kind cluster identified by `CLUSTER_NAME`.

The deletion task SHALL be idempotent — deleting a cluster that does not exist MUST NOT produce an error.

#### Scenario: Delete an existing cluster

- **WHEN** a developer runs `task cluster:delete` and the `opm-dev` cluster exists
- **THEN** the kind cluster named `opm-dev` is destroyed and its resources are freed

#### Scenario: Delete a nonexistent cluster

- **WHEN** a developer runs `task cluster:delete` and no cluster named `opm-dev` exists
- **THEN** the task SHALL complete without error

#### Scenario: Kind not installed

- **WHEN** a developer runs `task cluster:delete` and the `kind` binary is not on PATH
- **THEN** the task SHALL fail immediately with an error message that includes installation instructions

### Requirement: Cluster status task

The Taskfile SHALL provide a `cluster:status` task that reports whether the named cluster is running and displays its connection details.

The task SHALL first check whether the cluster exists via `kind get clusters`. If the cluster exists, the task SHALL display connection information via `kubectl cluster-info --context kind-{{CLUSTER_NAME}}`.

#### Scenario: Status of a running cluster

- **WHEN** a developer runs `task cluster:status` and the `opm-dev` cluster is running
- **THEN** the task SHALL display the cluster name and the output of `kubectl cluster-info` for that cluster's context

#### Scenario: Status when cluster does not exist

- **WHEN** a developer runs `task cluster:status` and no cluster named `opm-dev` exists
- **THEN** the task SHALL display a message indicating the cluster is not running (e.g., "Cluster 'opm-dev' is not running")

#### Scenario: Kind not installed

- **WHEN** a developer runs `task cluster:status` and the `kind` binary is not on PATH
- **THEN** the task SHALL fail immediately with an error message that includes installation instructions

### Requirement: Cluster recreate task

The Taskfile SHALL provide a `cluster:recreate` task that destroys and re-creates the cluster in a single command.

The task SHALL compose `cluster:delete` followed by `cluster:create` using Taskfile's task composition (the `task:` directive in `cmds`).

#### Scenario: Recreate an existing cluster

- **WHEN** a developer runs `task cluster:recreate` and the `opm-dev` cluster exists
- **THEN** the existing cluster is destroyed and a fresh cluster is created with the same name and configuration

#### Scenario: Recreate when no cluster exists

- **WHEN** a developer runs `task cluster:recreate` and no cluster named `opm-dev` exists
- **THEN** the delete step completes without error and a new cluster is created

### Requirement: Kind cluster configuration file

A kind cluster configuration file SHALL exist at `hack/kind-config.yaml` and SHALL be used by the `cluster:create` task.

The configuration SHALL define a single-node cluster. The file SHALL be valid kind configuration (kind: Cluster, apiVersion: kind.x-k8s.io/v1alpha4).

#### Scenario: Configuration file is valid

- **WHEN** a developer inspects `hack/kind-config.yaml`
- **THEN** the file contains a valid kind Cluster resource with `apiVersion: kind.x-k8s.io/v1alpha4` and a single node entry with role `control-plane`

#### Scenario: Create uses configuration file

- **WHEN** a developer runs `task cluster:create`
- **THEN** kind receives the `--config hack/kind-config.yaml` flag, applying the settings defined in the configuration file

### Requirement: Precondition checks on all cluster tasks

Every task in the `cluster:*` namespace SHALL include a Taskfile precondition that verifies the `kind` binary is available on PATH before executing any commands.

The precondition failure message SHALL include a URL to the kind installation documentation.

#### Scenario: Precondition format

- **WHEN** a `cluster:*` task checks for the kind binary
- **THEN** it uses a Taskfile `preconditions` entry with `command -v kind` and a message containing `https://kind.sigs.k8s.io/docs/user/quick-start/#installation`

### Requirement: Integration test task documentation

The existing `test:integration` task SHALL include a `summary` field documenting that a running cluster is required and how to create one using `task cluster:create`.

The task's runtime behavior (the `cmds` list) MUST NOT change.

#### Scenario: Test integration summary mentions cluster

- **WHEN** a developer runs `task test:integration --summary`
- **THEN** the output includes guidance that a running cluster is needed and references `task cluster:create`

#### Scenario: Test integration behavior unchanged

- **WHEN** a developer runs `task test:integration`
- **THEN** it executes `go test ./tests/integration/... -v` exactly as before, with no additional preconditions or dependencies on cluster tasks

### Requirement: `cluster:create` provisions a single-node kind cluster named by `CLUSTER_NAME` from `hack/kind-config.yaml`
The Taskfile SHALL provide a `cluster:create` task that provisions a single-node kind cluster using a version-controlled configuration file. The task SHALL use the `CLUSTER_NAME` Taskfile variable (default: `opm-dev`) as the kind cluster name and SHALL read the cluster configuration from `hack/kind-config.yaml`.

#### Scenario: Create cluster with defaults

- **WHEN** a developer runs `task cluster:create` with no variable overrides
- **THEN** a kind cluster named `opm-dev` is created using the configuration in `hack/kind-config.yaml` and the `kindest/node:v1.34.0` image

#### Scenario: Create cluster with custom name

- **WHEN** a developer runs `task cluster:create CLUSTER_NAME=my-test`
- **THEN** a kind cluster named `my-test` is created

#### Scenario: Kind not installed

- **WHEN** a developer runs `task cluster:create` and the `kind` binary is not on PATH
- **THEN** the task SHALL fail immediately with an error message that includes installation instructions (link to kind quickstart)

### Requirement: `cluster:create` selects the node image from the `K8S_VERSION` Taskfile variable
The `cluster:create` task SHALL use the `K8S_VERSION` Taskfile variable (default: `1.34.0`) to select the node image via `--image kindest/node:v{{K8S_VERSION}}`. Developers MAY override this to test against a different Kubernetes version.

#### Scenario: Create cluster with custom Kubernetes version

- **WHEN** a developer runs `task cluster:create K8S_VERSION=1.33.0`
- **THEN** a kind cluster named `opm-dev` is created using the `kindest/node:v1.33.0` image

### Requirement: The `cluster:controller` task installs the pinned controller without requiring a local registry container
The `cluster:controller` task SHALL install the pinned controller into the kind cluster and SHALL NOT require a local registry container to do so. Everything the flow resolves: core, the catalogs, and this repository's fixture modules, is published on GHCR, and the pinned controller's built-in `--registry` default routes both `opmodel.dev/*` and `testing.opmodel.dev/*` there.

#### Scenario: Install with no registry container running

- **WHEN** a developer runs `task cluster:controller` against a running kind cluster with no `opm-registry` container
- **THEN** the task SHALL install the controller, apply the Platform and RBAC, and report the reconciling controller version

### Requirement: The `cluster:controller` task remains idempotent and applies the cluster `Platform` singleton and the dev-only RBAC grant
The `cluster:controller` task SHALL remain idempotent, SHALL apply the cluster `Platform` singleton and the dev-only RBAC grant.

#### Scenario: Re-run is a no-op

- **WHEN** `task cluster:controller` is run a second time
- **THEN** it SHALL complete without error and without duplicating container arguments

### Requirement: The `cluster:controller` task confirms the controller can serve the cluster by waiting for `Ready` of the Platform's current generation
The `cluster:controller` task SHALL confirm the controller can actually serve the cluster by waiting for the `Ready` condition of `Platform/cluster` to be `True` for the Platform's current generation, that is with `status.observedGeneration` equal to `metadata.generation`, rather than for pod readiness or for `status.controllerVersion`, which the controller stamps on every reconcile whatever its outcome.

#### Scenario: Ready for the current generation confirms the controller can serve the cluster

- **WHEN** `Platform/cluster` has `Ready` `True` and `status.observedGeneration` equal to `metadata.generation`
- **THEN** the task SHALL confirm the controller can actually serve the cluster, rather than waiting for pod readiness or for `status.controllerVersion`

### Requirement: A `Ready=True` observed for an earlier generation does not satisfy the wait of `cluster:controller`
A `Ready=True` observed for an earlier generation (the Platform the install created, before the task applied the pinned one) SHALL NOT satisfy the wait. (Requirement: The `cluster:controller` task confirms the controller can serve the cluster by waiting for `Ready` of the Platform's current generation)

#### Scenario: Ready left over from an earlier generation

- **WHEN** `Platform/cluster` still carries `Ready=True` from the generation the install created, and the generation the task applied has not been observed or is stalling
- **THEN** the task SHALL keep waiting, and SHALL fail once its wait expires, printing both generations and the `Stalled` reason

### Requirement: The `cluster:controller` task fails when `Ready` is not `True` for the current generation and prints the Platform's state
If `Ready` is not `True` for the current generation within the task's wait, the task SHALL fail, and its message SHALL print the Platform's generation and observed generation, its `Ready` and `Stalled` conditions with their reasons and messages, and name the controller's log as the next place to look. (Requirement: The `cluster:controller` task confirms the controller can serve the cluster by waiting for `Ready` of the Platform's current generation)

#### Scenario: Controller that cannot build the Platform

- **WHEN** the installed controller stamps `status.controllerVersion` on `Platform/cluster` but sets `Ready=False` with `Stalled=True`, for example reason `BuildFailed` (`MaterializeFailed` on controller alpha.14)
- **THEN** the task SHALL fail once its wait expires, printing the `Stalled` reason and message
- **AND** it SHALL NOT report the controller as reconciling

### Requirement: A local registry for the kind flow requires setting `KIND_CUE_REGISTRY` explicitly
Pointing the kind flow at a local registry SHALL require setting `KIND_CUE_REGISTRY` explicitly. That variable SHALL default to empty. When it is unset the `cluster:controller` task SHALL pass no registry value, so a mapping an earlier opt-in run recorded stays until `opm controller install --reset-values`. The `cluster:controller` task SHALL NOT patch the controller Deployment.

#### Scenario: Default path reports its registry source

- **WHEN** `task cluster:controller` runs with `KIND_CUE_REGISTRY` unset
- **THEN** the task SHALL state that it sets no registry value, so the controller uses its built-in GHCR default unless an earlier run recorded a mapping, and SHALL NOT patch the Deployment

### Requirement: When `KIND_CUE_REGISTRY` is set the `cluster:controller` task verifies, joins and passes the registry mapping as a values file
When `KIND_CUE_REGISTRY` is set, and only then, the `cluster:controller` task SHALL verify the registry container is running, join it to kind's docker network, and pass the mapping to `opm controller install` as the controller module's registry value in a values file, so the mapping is recorded on the controller's instance and survives every later install. (Requirement: A local registry for the kind flow requires setting `KIND_CUE_REGISTRY` explicitly)

#### Scenario: Opt-in with the registry running

- **WHEN** `task cluster:controller KIND_CUE_REGISTRY='testing.opmodel.dev=opm-registry:5000+insecure,...'` runs and the registry container is up
- **THEN** the container is joined to kind's network, the controller's instance records the mapping as its registry value, and the controller Deployment carries the matching `--registry` argument

#### Scenario: Opt-in without the registry running

- **WHEN** `KIND_CUE_REGISTRY` is set and no registry container is running
- **THEN** the task SHALL fail with a message naming `task registry:start` and the option of unsetting the variable to use GHCR

### Requirement: The controller's registry is a command-line flag rendered from the registry value, not an environment variable
The controller's registry is a command-line flag the module renders from that value, not an environment variable: `--registry` wins over `OPM_REGISTRY`, which is read only when the flag is empty, and the controller overwrites `CUE_REGISTRY` in its own process environment. Setting either as a pod environment variable SHALL have no effect. (Requirement: When `KIND_CUE_REGISTRY` is set the `cluster:controller` task verifies, joins and passes the registry mapping as a values file)

#### Scenario: A pod environment variable does not set the controller's registry

- **WHEN** `OPM_REGISTRY` or `CUE_REGISTRY` is set as a pod environment variable on the controller
- **THEN** setting either as a pod environment variable SHALL have no effect

### Requirement: The `cluster:controller` task depends on the build task so the CLI binary it invokes exists and is current
The `cluster:controller` task SHALL ensure the CLI binary it invokes exists and is current before invoking it, by depending on the build task rather than assuming a previous build. The dependency SHALL reuse the build task's existing up-to-date check, so a tree whose binary is already current performs no rebuild and the task stays idempotent.

#### Scenario: Clean tree with no binary

- **WHEN** a developer runs `task cluster:controller` in a checkout that has never been built, against
  a running kind cluster
- **THEN** the CLI binary is built first and the controller install proceeds
- **AND** the task SHALL NOT fail reporting that the binary does not exist

#### Scenario: Binary already current

- **WHEN** `task cluster:controller` runs again with no source changes since the last build
- **THEN** no rebuild is performed
- **AND** the task completes as it did before, without duplicating any controller configuration

### Requirement: The `cluster:controller` task succeeds from a clean checkout and is callable unattended
The `cluster:controller` task SHALL therefore succeed from a clean checkout with no manual preparation beyond a running cluster, and SHALL be callable unattended: a caller that cannot answer a prompt or run a suggested command by hand, such as an automated test cleanup, SHALL NOT need one. (Requirement: The `cluster:controller` task depends on the build task so the CLI binary it invokes exists and is current)

#### Scenario: Called unattended by a test cleanup

- **WHEN** a destructive e2e test invokes `task cluster:controller` to rebuild the dev controller it tore
  down, in a worktree where the binary was never built
- **THEN** the task builds what it needs and restores the controller without developer intervention

### Requirement: `cluster:create:next` creates the dev cluster on the second tested Kubernetes version

`task cluster:create:next` SHALL build a kind node image of the Kubernetes version `K8S_NEXT_VERSION` in `Taskfile.yml` from the official release files, and SHALL create the cluster `CLUSTER_NAME` from `hack/kind-config.yaml` with that image. That variable SHALL be the one place that pins the version, until kind publishes a `kindest/node` image of it.

#### Scenario: Create the cluster on the second version

- **WHEN** a developer runs `task cluster:create:next`
- **THEN** the node image is built and a kind cluster named `opm-dev` is created with it
