# Tasks

## 1. End both waits at a failure

- [ ] 1.1 Add tests for the scenarios of the delta
- [ ] 1.2 Move the library pin to a version with `health.Failed`
- [ ] 1.3 Add `WaitHealthy` in `internal/kubernetes` and use it behind `--wait`, with the unchanged tasks
- [ ] 1.4 End `WaitForHealthy` in `internal/inventory` at the two reasons
- [ ] 1.5 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
