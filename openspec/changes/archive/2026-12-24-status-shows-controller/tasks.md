## 1. Show the controller's verdict and diff by the rules of apply

Seam: `query.PrintInstanceStatus`, `query.EvaluateInstanceHealth` and `executeInstanceDiff` against the fake cluster.
Evidence: none.

- [x] 1.1 Add tests for the scenarios of the deltas
- [x] 1.2 Let the `Ready` condition decide the headline and the exit code
- [x] 1.3 Show an instance that tracks no resource, with its own events
- [x] 1.4 Share the removal split of apply with diff
- [x] 1.5 Update the help and the upgrade note
- [x] 1.6 Run `task check:commit`, `task test:unit`, `task docs:bundle:check` and `task cite-lint`
