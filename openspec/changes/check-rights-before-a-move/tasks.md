# Tasks

## 1. Check the rights before a move

Seam: the command `opm instance handoff` against the fake API server of the earlier handoff tests, which now also answers `localsubjectaccessreviews` and `subjectaccessreviews` from a list of rules for each account. The tests that are there give their account all rights.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster: an account without rights, the YAML as printed and applied, an app that brings roles and a binding to a role of the cluster, a caller with the role `edit`, a controller with a default account and one with admin rights.

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 Read which account the controller uses
- [x] 1.3 List the rights that an app needs, and ask the cluster for each
- [x] 1.4 Write the YAML
- [x] 1.5 Add the check to the move, and standard output to the command
- [x] 1.6 Correct the help of the command and the README
- [x] 1.7 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
