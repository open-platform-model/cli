## MODIFIED Requirements

### Requirement: Lint and unit mirror the push workflow
The `lint` job SHALL run golangci-lint at the version the file `.golangci-lint-version` names and the `unit` job SHALL run `go test ./internal/...`, both on the Go version `go.mod` names, exactly as the push-triggered CI workflow does.

#### Scenario: Lint violation fails the PR
- **WHEN** the pull request introduces a lint violation
- **THEN** the `lint` job exits non-zero

#### Scenario: Unit failure fails the PR
- **WHEN** the pull request introduces a failing unit test
- **THEN** the `unit` job exits non-zero

### Requirement: Integration tests use an ephemeral kind cluster with CRDs installed

The `integration` job SHALL run once for each tested Kubernetes version, with `fail-fast` off. Each run SHALL create a kind cluster `opm-dev` from `hack/kind-config.yaml` with kind v0.33.0 (checksum-verified), install the CRDs with `opm controller install --crds-only`, run the integration programs under `tests/integration/`, and delete the cluster with `if: always()`.

#### Scenario: CRDs installed before any program runs
- **WHEN** the integration job starts
- **THEN** the kind cluster is created and the CRDs are installed before the first integration program runs

#### Scenario: Cluster deleted after tests
- **WHEN** the integration job finishes, whether the programs passed or failed
- **THEN** the kind cluster is deleted

#### Scenario: Both versions report their own check
- **WHEN** an integration program fails on Kubernetes 1.38 only
- **THEN** `Integration Tests (Kubernetes 1.38)` fails and `Integration Tests` runs to its end

#### Scenario: The pinned image keeps the check name
- **WHEN** the integration job runs on the node image pinned by digest
- **THEN** its check is `Integration Tests`, and the run on the next version is `Integration Tests (Kubernetes 1.38)`
