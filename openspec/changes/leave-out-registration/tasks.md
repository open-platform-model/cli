## 1. Remove the provider upgrade gate

- [x] 1.1 Remove the gate, its sources, its tests, its help text and its docs page
- [x] 1.2 Keep the tests of `status.requiredContracts`
- [x] 1.3 Run `task check:commit` and `task test:unit`

## 2. Leave the registration out

Seam: `apply.Execute` and the diff against the fake cluster.
Evidence: none.

- [x] 2.1 Add tests for the scenarios of the `provider-registration` delta
- [x] 2.2 Leave the registration out of the apply, warn, and refuse for a serving one
- [x] 2.3 Leave it out of `opm instance diff` for a CLI-owned instance
- [x] 2.4 Update the help, the upgrade note and the diagnostics page
- [x] 2.5 Run `task check:commit`, `task test:unit`, `task docs:bundle:check` and `task cite-lint`
