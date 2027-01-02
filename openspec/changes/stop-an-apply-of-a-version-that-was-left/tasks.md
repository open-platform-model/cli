# Tasks

## 1. The stop

Seam: the commands `apply` and `rollback` against a test API server.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster.

- [x] 1.1 Add tests for the scenarios of the deltas
- [x] 1.2 `internal/workflow/apply`: ask `LeftBehind` before the first write
- [x] 1.3 Add `--allow-rolled-back` to `opm instance apply` and `opm module apply` with their help
- [x] 1.4 `opm instance rollback`: the line at the end and the help; the README
- [x] 1.5 Run the unit tests, `task check:commit`, `task cite-lint` and `task docs:bundle:check`
