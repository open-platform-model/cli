## 1. Check a provider upgrade before the first write

Seam: `apply.Execute` against the fake cluster, with fake provider sources.
Evidence: none.

- [ ] 1.1 Add tests for the scenarios of both spec deltas
- [ ] 1.2 Record `status.requiredContracts` from the render
- [ ] 1.3 Add the provider gate to `internal/workflow/apply` and give the two apply commands its sources
- [ ] 1.4 Update the help of both apply commands and add the diagnostics page
- [ ] 1.5 Run `task check:commit` and `task test:unit`
