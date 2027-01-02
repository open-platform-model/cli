# Tasks

## 1. Wait for the health that the controller reports

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 Read `status.lastHandledReconcileAt` and add `WaitForHealthy` in `internal/inventory`
- [x] 1.3 Call it from the apply of a controller-managed instance with `--wait`, and say an interrupt
- [x] 1.4 Correct the help of `--wait` and `--timeout`, the README and the comment of the option
- [x] 1.5 Go on while the controller reports that it is at work
- [x] 1.6 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
