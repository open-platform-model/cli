## 1. Guard commands on a controller-managed instance

Seam: the workflow and command functions against a fake cluster.
Evidence: the tests of each scenario.

- [x] 1.1 Add tests for the scenarios of the deltas
- [x] 1.2 Wait for the takeover before a delete, and count what is gone
- [x] 1.3 Refuse or warn about the flags, and list the removals in the dry run
- [x] 1.4 Refuse the apply of an instance that a ModulePackage installs
- [x] 1.5 Update the help texts and the install page
- [x] 1.6 Run `task check:commit`, `task test:unit`, `task docs:bundle:check` and `task cite-lint`
