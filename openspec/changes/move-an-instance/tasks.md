# Tasks

## 1. Move a healthy instance there and back

Seam: `handoff.ToController` and `handoff.ToCLI` against a fake cluster, and the command's flags and output.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster with a web app and an app with a volume.

- [ ] 1.1 Add tests for the scenarios of both deltas
- [ ] 1.2 Read `spec.serviceAccountName` and an absent `spec.prune` into the record
- [ ] 1.3 Add `PatchHandover` and `ReleaseFinalizer` to `internal/inventory`
- [ ] 1.4 Split the words of `opm instance delete` off the wait for the controller to let go
- [ ] 1.5 Let `WaitForReconcile` go on while the controller is at work
- [ ] 1.6 Add `internal/workflow/handoff` with the move, the wait and the count of the objects
- [ ] 1.7 Add the command and its help
- [ ] 1.8 Correct the README, the page `provider-not-registered` and the upgrade notes
- [ ] 1.9 Run the unit tests, `go vet`, the linter, `task openspec:check`, `task cite-lint` and `task docs:bundle:check`
