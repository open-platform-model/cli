## 1. Refuse what the controller refuses

Seam: the delete of `opm instance delete` against the fake cluster.
Evidence: none.

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 Refuse without spec.prune, leave out leaving users, read again before the delete
- [x] 1.3 Update the docs page and the upgrade note
- [x] 1.4 Run `task check:commit`, `task test:unit`, `task docs:bundle:check` and `task cite-lint`
