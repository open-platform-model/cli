## ADDED Requirements

### Requirement: `cluster:create:next` creates the dev cluster on the second tested Kubernetes version

`task cluster:create:next` SHALL build a kind node image of the Kubernetes version `K8S_NEXT_VERSION` in `Taskfile.yml` from the official release files, and SHALL create the cluster `CLUSTER_NAME` from `hack/kind-config.yaml` with that image. That variable SHALL be the one place that pins the version, until kind publishes a `kindest/node` image of it.

#### Scenario: Create the cluster on the second version

- **WHEN** a developer runs `task cluster:create:next`
- **THEN** the node image is built and a kind cluster named `opm-dev` is created with it
