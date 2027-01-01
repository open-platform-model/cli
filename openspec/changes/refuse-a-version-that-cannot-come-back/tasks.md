# Tasks

## 1. The check of an apply

Seam: the commands `apply`, `history` and `rollback` against a test API server. A test stands in for the builds.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster.

- [ ] 1.1 Add tests for the scenarios of the deltas
- [ ] 1.2 `internal/workflow/render`: build from what a revision holds
- [ ] 1.3 `internal/workflow/apply`: the second build, its result in the revision, and the line about it
- [ ] 1.4 Ask it also before an apply is stopped

## 2. What is refused

Seam: as above.
Evidence: as above.

- [ ] 2.1 `internal/workflow/rollback`: each refusal, and what is named
- [ ] 2.2 `opm instance history`: the mark in the table, the fields in `yaml` and `json`
- [ ] 2.3 The help of the commands and the README
- [ ] 2.4 Run the unit tests, `task check:commit`, `task cite-lint` and `task docs:bundle:check`
