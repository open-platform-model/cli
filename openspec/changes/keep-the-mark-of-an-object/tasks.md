# Tasks

## 1. Keep the mark of an object

Seam: `apply.Execute` against the fake API server of the apply tests, with `Request.WithoutFiles` given by the test; `handoff.ToController` with `handoff.BuildRecord` given by the test, against the API server of the handoff tests; `opm instance diff` unchanged.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster with the controller 1.8.0: a mark only in the files, only in the module, only by hand, and both in the files and by hand, for an apply and for a move there and back.

- [ ] 1.1 Add tests for the scenarios of the delta
- [ ] 1.2 Refuse the mark in `opm instance apply` and its dry run
- [ ] 1.3 Judge marked objects in the checks of the move as the controller does
- [ ] 1.4 End the wait of the move without the objects that the controller leaves out
- [ ] 1.5 Correct the help of both commands and the README
- [ ] 1.6 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
