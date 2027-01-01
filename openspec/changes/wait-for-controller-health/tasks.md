# Tasks

## 1. Wait for the health that the controller reports

- [ ] 1.1 Add tests for the scenarios of the delta
- [ ] 1.2 Read `status.lastHandledReconcileAt` and add `WaitForHealthy` in `internal/inventory`
- [ ] 1.3 Call it from the apply of a controller-managed instance with `--wait`, and say an interrupt
- [ ] 1.4 Correct the help of `--wait` and `--timeout`, the README and the comment of the option
- [ ] 1.5 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
