# Tasks

## 1. Keep the owner during an apply

Seam: `apply.Execute` against the fake API server of the apply tests, with the owner changed at a given request.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster: an apply that is slow because of a webhook, and a move while it runs.

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 Write the spec only to the version of the record whose owner was read
- [x] 1.3 Look at the owner before the first change and before the prune
- [x] 1.4 Say what was left behind
- [x] 1.5 Correct the help of `opm instance apply` and the README
- [x] 1.6 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
