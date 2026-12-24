## 1. Guard the delete of a provider

Seam: the delete of `opm instance delete` against the fake cluster.
Evidence: none.

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 Refuse the delete of a provider in use and add `--force-provider`
- [x] 1.3 Remove the registration with a provider that the CLI applies
- [x] 1.4 Update the help, the docs page and the upgrade note
- [x] 1.5 Run `task check:commit`, `task test:unit`, `task docs:bundle:check` and `task cite-lint`
