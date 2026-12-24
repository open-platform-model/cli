## 1. Remove the provider upgrade gate

- [ ] 1.1 Remove the gate, its sources, its tests, its help text and its docs page
- [ ] 1.2 Keep the tests of `status.requiredContracts`
- [ ] 1.3 Run `task check:commit` and `task test:unit`

## 2. Leave the registration out

Seam: `apply.Execute` and the diff against the fake cluster.
Evidence: none.

- [ ] 2.1 Add tests for the scenarios of the `provider-registration` delta
- [ ] 2.2 Leave the registration out of the apply, warn, and refuse for a serving one
- [ ] 2.3 Leave it out of `opm instance diff` for a CLI-owned instance
- [ ] 2.4 Update the help, the upgrade note and the diagnostics page
- [ ] 2.5 Run `task check:commit`, `task test:unit`, `task docs:bundle:check` and `task cite-lint`
