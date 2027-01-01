# Tasks

## 1. Name what the controller will not apply

Seam: `apply.Execute` against the fake API server of the apply tests, with `Request.WithoutFiles` given by the test; `render.FileOnlyFields` and `kubernetes.FieldsOnlyIn` by themselves; `render.WithoutFiles` with the offline registry of the render tests; the command `opm instance diff`.
Evidence: the tests of the scenarios, and the real `opm` in a kind cluster with a controller: an app whose files set a memory limit, an annotation, an object and a mark, and one whose files set nothing.

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 Compare two builds of an object, and of an instance
- [x] 1.3 Build the instance without its files
- [x] 1.4 Warn in `opm instance apply` and its dry run
- [x] 1.5 Compare with the second build in `opm instance diff`, and list the fields of the files
- [x] 1.6 Correct the help of both commands and the README
- [x] 1.7 Run the unit tests, `go vet`, the linter, `task openspec:check` and `task cite-lint`
