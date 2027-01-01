# Tasks

## 1. The last healthy version, the limit and the update

Seam: the commands `apply`, `history` and `rollback` against a test API server.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster, with an instance from the release 1.6.0.

- [x] 1.1 Add tests for the scenarios of the deltas
- [x] 1.2 `internal/inventory`: read the limit, and count the running version as the last entry
- [x] 1.3 `internal/workflow/apply`: add the version that ran before, use the limit, and say when values are too large
- [x] 1.4 `internal/workflow/rollback`: choose the version without a number, and refuse one without its values
- [x] 1.5 `opm instance rollback` and `opm instance history`: the optional number, the versions passed over, the messages and the help
- [x] 1.6 Say it in the README
- [x] 1.7 Run the unit tests, `task check:commit`, `task cite-lint` and `task docs:bundle:check`
