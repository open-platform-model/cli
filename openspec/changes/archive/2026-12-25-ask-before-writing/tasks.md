## 1. Ask the cluster before writing

Seam: the kubernetes and workflow functions against a fake cluster.
Evidence: the tests of each scenario.

- [x] 1.1 Add tests for the scenarios of the deltas
- [x] 1.2 Dry run every object before the first write
- [x] 1.3 Replace a finished Job that changed
- [x] 1.4 Compare the diff with the dry run and hide Secret values
- [x] 1.5 Update the help texts and the install page
- [x] 1.6 Run `task check:commit`, `task test:unit`, `task docs:bundle:check` and `task cite-lint`
