# Tasks

## 1. Take over the entry in the way

Seam: `kubernetes.TakeOverRefused` and the apply workflow against a fake cluster.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster.

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 Add `TakeOverRefused` in `internal/kubernetes`: ask the library, patch, check again, name the other program
- [x] 1.3 Call it in the preflight of the apply workflow after the finished tasks are sorted out, and print the lines
- [x] 1.4 Repair an object in its turn when the preflight left it out
- [x] 1.5 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
