# Tasks

## 1. Remember, show and bring back

Seam: the commands `apply`, `history` and `rollback` against a test API server; `inventory` and `render` for what no command shows.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster with and without a Platform.

- [ ] 1.1 Add tests for the scenarios of the deltas
- [ ] 1.2 `internal/platform`: give the catalogs of a deps platform as path and version, and generate one from noted catalogs
- [ ] 1.3 `internal/workflow/render`: take the catalogs, the platform flag and `--skip-unprovided` in `RecordOpts`
- [ ] 1.4 `internal/inventory`: read the list, write it as a whole, and say whether the definition has it
- [ ] 1.5 `internal/workflow/apply`: remember a version, look at its health before a change and after the wait, and report an outcome
- [ ] 1.6 `internal/workflow/rollback`: choose the revision, build it and apply it
- [ ] 1.7 Add `opm instance history` and `opm instance rollback` with their help
- [ ] 1.8 Name both commands in the README, and the term in the glossary
- [ ] 1.9 Run the unit tests, `task check:commit`, `task cite-lint` and `task docs:bundle:check`
