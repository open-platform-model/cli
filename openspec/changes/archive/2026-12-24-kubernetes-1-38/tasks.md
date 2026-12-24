## 1. Linter

- [x] 1.1 Move golangci-lint to v2.14.0, drop the committed schema, and keep the findings at zero.
- [x] 1.2 Update the configuration check, its scenarios and `references/lint-config.md`.

## 2. Go and libraries

- [x] 2.1 Require Go 1.27.5, move the Kubernetes libraries to v0.38.0, and set the version in every workflow.

## 3. Kubernetes 1.38

- [x] 3.1 Add the tasks that build the node image and create the cluster.
- [x] 3.2 Run the integration job and the cluster e2e job on both versions.
- [x] 3.3 Name the tested versions and the Go floor on the install page.
