# Tasks

## 1. End both waits at a failure

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 Move the library pin to a version with `health.Failed`
- [x] 1.3 Add `WaitHealthy` in `internal/kubernetes` and use it behind `--wait`, with the unchanged tasks
- [x] 1.4 End `WaitForHealthy` in `internal/inventory` at the two reasons
- [x] 1.5 Let an old report of a stuck rollout not end either wait
- [x] 1.6 Judge all objects at one look, and end when another version is applied
- [x] 1.7 Name how a failed task runs again
- [x] 1.8 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
