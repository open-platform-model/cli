## 1. Record what was applied, and say what happened

Seam: `apply.Execute` and `inventory.ApplySpec` against the fake cluster.
Evidence: none.

- [x] 1.1 Add tests for the scenarios of the deltas
- [x] 1.2 Record the union after a failed or interrupted apply, and keep what `--no-prune` skips
- [x] 1.3 Write an empty values map so that the API server accepts it
- [x] 1.4 Report refused and pruned objects, and end with one closing line
- [x] 1.5 Pass the CRD gates from the OpenAPI document and extend `opm-cli-user`
- [x] 1.6 Update the docs and the upgrade note
- [x] 1.7 Run `task check:commit`, `task test:unit`, `task docs:bundle:check` and `task cite-lint`
