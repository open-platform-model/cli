# Build report: library-json-render-output

Base: main

The local branch `main` of the build's checkout was 9 commits behind `origin/main` (`c8d62cc8`). The branch starts at `origin/main`, so every range of the build used `origin/main`. The fresh-base check printed `FRESH`.

## Slices and commits

| Slice | Commit | Title | Role |
| --- | --- | --- | --- |
| S1 | `ca39dda3` | `test(render): cover the export of the kernel's JSON and value sources` | tests commit |
| S1 | `e81f18b1` | `fix(deps): build the cli on library v1.0.0-beta.13` | code commit |

The tests commit also holds `questions.yaml` and `questions.yaml.sha256`, with the new lookups of three claims (below). The change makes no docs commit.

## Before the first slice

- The plan gate was recorded before this build (`e9c93c27`), and the draft pull request open-platform-model/cli#423 was open. The build recorded no gate and pushed nothing.
- Claims: `claims check` listed three claims whose source is no tracked file: library `v1.0.0-beta.13` is published as a Go module version (true), the release pull request of the library is open (false), and the library release `v1.0.0-beta.13` exists (true). The session looked each one up again (`go list -m`, the merged release pull request open-platform-model/library#276, the GitHub release, not a draft). Each mark stayed the same, and `claim update` recorded the new read.
- The base checks on the plan head: `task check:commit` exit 0 (`Totals: 70 passed, 0 failed`); `task test:unit` exit 0 (34 packages ok); the e2e suite exit 0 (48 passed, 6 skipped).

## Slice S1: the cli builds on library 1.0.0-beta.13

- Test writer. One helper, `compiledObject`, builds a `*kernel.Compiled` from CUE text with the bytes of `cue.Value.MarshalJSON` in its `JSON` field, and `digest_test.go` and `render_test.go` share it. The helper that built `object.Resource` is gone. `TestExportAndDigest_IsTheLibraryDigestOfTheExport` also expects the exported objects in the order of the compiled objects, with the same JSON bytes, instance, component and transformer at each index. `TestExportAndDigest_ExportFailureNamesComponentAndTransformer` replaces `TestExportAndDigest_ExportFailureIsAGeneralError`: a compiled object whose JSON is a list, with the component `broken-list` and its own transformer, gives the general error code, the words `converting rendered resources`, both names in the message and an `*object.ExportError` with both fields. `TestResolveModuleValues_FallbackDebugValues` and `TestLoadValuesSources_InOrderWithFileOrigin` read no result value of the validation. Each one validates the sources alone, then with one more source that holds the expected value (it passes), then with one more source that holds another value. The last call must be refused as a `*liberrors.ConfigValidationError` with `conflicting values` and a position in each of the two sources. No schema pins the value. The two calls in `validation_test.go` and `internal/cmdutil/output_test.go` take one result. The test writer also made task 1.8 (`object.Export(out.Compiled)` in `tests/integration/render-parity/main.go`), because that file matches the test-file pattern `tests/**`.
- Red check. It ran in a detached scratch worktree of the plan head, as in the controller's build of the same move, because the tests do not compile on the pin of the tests commit (`v1.0.0-beta.11`). In the scratch worktree, `go get github.com/open-platform-model/library@v1.0.0-beta.13` and `task tidy` changed only the library line of `go.mod` and the two library lines of `go.sum`. The test writer added compile-only stubs (a "not implemented" panic) to `exportAndDigest` in `render.go` and to `validateValuesFiles` in `module.go`. The session ran the red check again itself in that worktree: `TestExportAndDigest_IsTheLibraryDigestOfTheExport` and `TestExportAndDigest_ExportFailureNamesComponentAndTransformer` failed on `panic: not implemented`. `go vet tests/integration/render-parity/main.go` exited 0 there. The session removed the scratch worktree with the stubs after the tests commit. The tests commit holds test files and the two ledger files only.
- Code writer. `go get github.com/open-platform-model/library@v1.0.0-beta.13`, then `task tidy`: `go.mod | 2 +-`, `go.sum | 4 ++--`, the library lines only. `exportAndDigest` takes `[]*kernel.Compiled`, and the render workflow passes `out.Compiled` to it. Its doc comment says that the kernel has made the JSON and that the export only decodes it. `validateValuesFiles` returns the error of `ValidateConfigDetailed`, and `opm module vet` takes its one result. The pin of the controller's install module in `internal/controller/pin.go` and the embedded CRDs did not change.
- Test lock against `ca39dda3`: no test file differs.

Production files changed: `go.mod`, `go.sum`, `internal/workflow/render/render.go`, `internal/workflow/render/module.go`, `internal/cmd/module/vet.go`. Test files changed: 6 (`digest_test.go`, `render_test.go`, `module_test.go` and `validation_test.go` of `internal/workflow/render`, `internal/cmdutil/output_test.go`, and `tests/integration/render-parity/main.go`).

The text of a failed export, before and after. The inner text is the library's `ExportError`; the leading words and the exit code are the cli's.

- Before (library `v1.0.0-beta.11`): `converting rendered resources: export resource <index> (<resource>): <step>: <cause>`, exit code 1 (general error).
- After (library `v1.0.0-beta.13`): `converting rendered resources: export object <index> (component "<component>", transformer "<transformer>"): <cause>`, exit code 1 (general error). `TestExportAndDigest_ExportFailureNamesComponentAndTransformer` holds the component, the transformer, the leading words and the exit code.

## Task 1.9: the compare of the output

`opm` was built from `origin/main` at `c8d62cc8` (library `v1.0.0-beta.11`) and from the working tree of the code commit `e81f18b1` (library `v1.0.0-beta.13`). `go version -m` shows the library version of each binary. Each binary ran `opm module build . --name cmp` in each module folder, with a fresh home folder that holds only the default config of `opm config init`. `KUBECONFIG`, `OPM_CONFIG`, `CUE_REGISTRY` and `OPM_REGISTRY` were unset, so the default mapping of the cli was used (GHCR). Each run exited 0, and the standard output of the two binaries is equal byte for byte.

| Module | Objects | Bytes | sha256 of the YAML, both binaries |
| --- | --- | --- | --- |
| `tests/fixtures/modules/podinfo` | 2 | 2713 | `535b4b3fd9cb76c1a8c6f2c6654f6147f9e037c180299997b2edbb373ed5473b` |
| `templates/minimal` | 1 | 1451 | `e66165f90742e7875d41dc5653016584ce2d357e2bbeaff3404a818932176ca9` |
| `templates/standard` | 2 | 2377 | `a8055fba82627229e135bd18bd76e738fead586063422121f9ff3c1ebfc4e621` |
| `templates/advanced` | 8 | 10053 | `1e30cee782384ea5f403386f78dcf3e91c1a2dbd9ba90044f4694d667636c173` |

The byte counts differ from those of the plan's trial, because the trial used the instance names `cmp-<module>` and this compare used `cmp`, as task 1.9 says. Beyond the task: `opm module build . --name cmp -o json` on `templates/advanced` is equal too (12477 bytes, `2222d28db1fc64cdc72faebdf9689fa27244a105e158edafd2f3f1d2161f04bc`). `opm module vet .` on the podinfo fixture exits 0 with both binaries, and its lines differ only in the clock time and in the path of the home folder.

## Task 1.10: the render-parity program

- `go run tests/integration/render-parity/main.go` with no registry set: exit 0, `SKIP: neither OPM_REGISTRY nor CUE_REGISTRY is set`.
- The session ran it again with the default mapping of the cli (`testing.opmodel.dev=ghcr.io/open-platform-model,opmodel.dev=ghcr.io/open-platform-model,registry.cue.works`) in `CUE_REGISTRY` and `OPM_REGISTRY`, and `OPM_ITEST_RENDER_PARITY=1`: exit 0, `PASS: render-parity`. Both paths gave `sha256:484b840f7701a8a9125347fb56a3be24b7097259e4bd933badfdee10b4ad056a` (2 resources).

## Decisions of the build session

- The red check ran on a scratch worktree with the new pin and stubs, as above. The plan puts the pin move in the code commit, so the tests commit cannot compile on its own pin.
- Task 1.8 is in the tests commit, because `tests/integration/render-parity/main.go` matches the test-file pattern `tests/**`, and a code writer may not change a test file.
- The session ran tasks 1.9 and 1.10 itself. They are checks with no write to the repo.
- The test command. `task test` runs `task test:integration`, which needs the cluster `kind-opm-dev`, and the plan uses no cluster. The build ran the form of task 1.11: `task test:unit` and `env -u OPM_CONFIG go test ./tests/e2e/... -count=1 -timeout 25m`, with `KUBECONFIG` unset and `HOME` on an empty folder. No integration program of `task test:integration` ran, so the owner's earlier answer that leaves out `tests/integration/apply-staging` (open-platform-model/cli#402) is not needed here. No local registry ran: the default mapping on GHCR serves the fixtures at the versions of the tree.
- The guards of the values validation. The break check ran in the scratch worktree. With the content of the debugValues source emptied, `TestResolveModuleValues_FallbackDebugValues` failed on its first validation (`Received unexpected error`). With the content of each values file emptied, `TestLoadValuesSources_InOrderWithFileOrigin` failed the same way. Then the session restored `values.go`, and both tests passed.

## Assumptions of the writers

- Test writer. `compiledObject(t, component, src)` in `render_test.go` is the one helper of the design; the failure test sets its own transformer after the helper (question: which helper is the one helper). "No wrapper between them" is checked by the input type `[]*kernel.Compiled` and by the same bytes and provenance at each index, not by pointer identity (question: how to see that no wrapper is used). "Exactly one `object.Export`" rests on the digest that equals `RenderDigest` of the returned set (question: how to see one call). A conflict is checked by the typed `ConfigValidationError`, the CUE text `conflicting values` and a position in each source; the repo's no-text rule covers non-test code only (question: type or text). The three digest objects have the components deployment, service and config in place of `web` each, so that the order check can tell them apart; the digest reads only the JSON (question: do the inputs stay).
- Code writer. None.
- Docs writer. The main specs under `openspec/specs/` change through the deltas at archive (question: are they a doc of this pass). No doc of `docs/site/` names the words of a failed export (question: does the site need a note).

## Bugs, fix slices and leads

None.

## Disputed tests

None.

## Guard tests

- `TestResolveModuleValues_FallbackDebugValues` and `TestLoadValuesSources_InOrderWithFileOrigin` guard that the values of a source reach the validation (the scenarios of the specs `mod-vet` and `validation-output` stay as they are). They passed the break check above.
- `TestExportAndDigest_IgnoresTheManagedByValue`, `TestExportAndDigest_AnotherLabelMovesTheDigest` and `TestExportAndDigest_DiffersFromTheRetiredDigest` guard "The render digest is the library's". Their assertions did not change, only their builder. They go through the stubbed function, so they were red on the stub and pass on the code.
- `TestRefuseDuplicateIdentities_TwoRegistrations`, `_DistinctIdentities`, `_NamelessValueIsSkipped` and `_EmptyRender`, and `TestPrintValidationError_UsesGroupedFormatting` and `TestPrintValidationError_KernelErrorGroupsPositions`: existing tests whose assertions did not change, with builders or calls moved to the new library API. No break check ran for them, as in the earlier moves of this repo.
- The three scenarios of `pkg-types` are proven by the existing `depguard` rule in `.golangci.yml` and by the absence of `pkg/core` and `pkg/resourceorder`. No new test.

## Checks

Each check ran alone, and the session read its exit code.

- Red check: as above.
- Test lock after the code writer: no test file differs from `ca39dda3`.
- At the code commit (session): `task test:unit` exit 0 (34 packages ok); the e2e suite exit 0 (48 passed, 6 skipped); `task check:commit` exit 0 (`0 issues.`, `Totals: 70 passed, 0 failed`).
- Task 1.11 (code writer): `go build ./...`, `go vet tests/integration/render-parity/main.go`, `task fmt:check`, `task vet`, `task lint` (`0 issues.`), `task openspec:check` (70 passed), `task test:unit`, the e2e suite and `task docs:bundle:check`, each exit 0.
- Skips of the e2e suite, the same as on the base: `TestE2E_InstanceBuild_SkewWarnsByDefault` and `TestE2E_InstanceBuild_SkewRefusedByConfig` (`no catalog build older than v4.9.0 exists on core 1 to skew against (the examples pin v4.9.0)`); `TestE2E_Controller_InstallUninstallLifecycle`, `TestE2E_InstanceBuild_ReadsTheNamedContextsClusterPlatform`, `TestE2E_ThinEditor_ValuesRoundTrip` and `TestE2E_Delete_ControllerOwnedDelegates`, because no cluster is reachable.
- Not run: the cluster tests and the integration programs of `task test:integration`. The required check `E2E (kind, embedded operator)` runs only on a pull request that touches `internal/controller/` or `templates/`, and this change touches neither.
- Failed checks: none.
- A rule of the brief that a writer broke: the code writer made its four edits of Go source with a short python script, not with the Edit tool. The session read the whole diff before the commit. It holds only the lines of the plan, in the three production files, and no test file.
- Tools: `GOTOOLCHAIN=go1.26.10`; golangci-lint 2.11.4 (the version of `.golangci-lint-version`) first on `PATH`; Task 3.52.0.

Project rules: i2c.yaml repo.rules.commit, i2c.yaml repo.rules.release, AGENTS.md ## Text rules

Check command: `task check:commit`, exit 0 at the code commit

Docs commit: none, no doc changed.

### Answers

None.

## After verify

Verify gave one finding, marked borderline: the title of the tests commit `ca39dda3` holds the acronym JSON in upper case, and the subject rule says lowercase. The session reads this as no breach: titles on `main` write acronyms in upper case (CRDs, CUE), and the squash drops the branch title. The commit stays as it is, and the owner sees the point at the result gate. No fix round ran, and no code or test changed after verify.

Not run on this machine, in the build or in verify: `task test:integration`, which needs a cluster. The render-parity program ran alone against the public registry and passed.
