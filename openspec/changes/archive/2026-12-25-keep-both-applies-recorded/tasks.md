## 1. Never replace an inventory the command has not seen

Seam: `apply.Execute` and `apply.DeleteRecorded` against the fake cluster.
Evidence: two applies at the same moment on a kind cluster.

- [x] 1.1 Add tests for the scenarios of the deltas
- [x] 1.2 Write the status with the resourceVersion of the spec write, and record the union after another write
- [x] 1.3 Delete the record only when no other command wrote its inventory
- [x] 1.4 Run `task check:commit`, `task test:unit`, `task docs:bundle:check` and `task cite-lint`
