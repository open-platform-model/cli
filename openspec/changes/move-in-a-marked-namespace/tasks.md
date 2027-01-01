# Tasks

## 1. Move an instance in a namespace with an annotation

Seam: `handoff.ToController` and `handoff.ToCLI` with `handoff.BuildRecord` given by the test, against the API server of the handoff tests; the command `opm instance handoff` for what it prints at its end.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster with the controller 1.8.0: a move there and back with each annotation, one that is set during the move, and a delete after each move that does what the command said.

- [ ] 1.1 Add tests for the scenarios of the delta
- [ ] 1.2 Refuse the move into a suspended namespace
- [ ] 1.3 Leave `spec.prune` out when the namespace says something, and judge with it what the controller deletes
- [ ] 1.4 Say at the end what a delete does and what decides it
- [ ] 1.5 Correct the help of the command and the README
- [ ] 1.6 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
