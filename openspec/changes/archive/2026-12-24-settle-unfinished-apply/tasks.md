## 1. Record only the instance's own, under both identities

Seam: `apply.Execute` and `apply.DeleteRecorded` against the fake cluster.
Evidence: none.

- [x] 1.1 Add tests for the scenarios of the deltas
- [x] 1.2 Judge what `--no-prune` keeps, and keep and accept both identities
- [x] 1.3 Reword the lines of a fixed field, a missing namespace and a timeout
- [x] 1.4 Run `task check:commit`, `task test:unit`, `task docs:bundle:check` and `task cite-lint`
