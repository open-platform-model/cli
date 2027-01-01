# Tasks

## 1. Check before a move

Seam: the command `opm instance handoff` against a fake API server, with `handoff.BuildRecord` replaced; `render.FileOnlyFieldsOf` and `inventory.GitWriter` by themselves.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster: an app that was scaled by hand, an app whose files set a memory limit, a trait, an autoscaler and an annotation, each refusal, and five modules that nobody touched.

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 Add `render.FromRecord`
- [x] 1.3 Add the comparison by field and `render.FileOnlyFieldsOf`
- [x] 1.4 Read `spec.suspend` and who writes the record from Git
- [x] 1.5 Add the checks of both directions, `--force` and `--dry-run`
- [x] 1.6 Correct the help of the command and the README
- [x] 1.7 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
