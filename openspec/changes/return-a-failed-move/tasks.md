# Tasks

## 1. Take a failed move back

Seam: the command `opm instance handoff` against a fake API server.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster: an account that does not exist, one without rights, one that may only read, a version that the registry does not have, Ctrl-C, and the way back without a working controller.

- [ ] 1.1 Add tests for the scenarios of the delta, and correct the earlier ones that expect a failed move to stay
- [ ] 1.2 Add `RestoreHandover` to `internal/inventory`
- [ ] 1.3 Limit the wait for a controller without a ready replica
- [ ] 1.4 Judge `Drifted` and the managed-by label before the move counts as done
- [ ] 1.5 Take the instance back after a failure, an interrupt and the time limit, and word each end
- [ ] 1.6 Correct the help of the command
- [ ] 1.7 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
