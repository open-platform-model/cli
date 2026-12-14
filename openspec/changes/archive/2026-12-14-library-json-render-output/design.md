# Design

## Context

The cli renders through the library's Kernel and reads the result with the library's Kubernetes tier, `opm/k8s/object`. See `proposal.md` for the two library releases that this change takes.

Until library 1.0.0-beta.11 the kernel returned each rendered object as a live CUE value. The render workflow wrapped the list with `object.Resources`, and `object.Export` exported each object from CUE and decoded it. From 1.0.0-beta.12 the kernel makes the JSON of each object once, when it renders. `kernel.Compiled` holds `JSON []byte`, the wrapper type is gone, and `object.Export` takes `[]*kernel.Compiled` and only decodes.

From 1.0.0-beta.13, `Kernel.ValidateConfigDetailed(schema, sources)` returns `error`. Before, it returned the merged value and an error.

The cli names the removed API in few places:

- Production code: `internal/workflow/render/render.go` (the call of the export and the signature of its helper), `internal/workflow/render/module.go` and `internal/cmd/module/vet.go` (one call of the validation each, which drops the value).
- The integration program `tests/integration/render-parity/main.go` (one call of the export).
- Five test files: `digest_test.go`, `render_test.go`, `module_test.go` and `validation_test.go` of `internal/workflow/render`, and `internal/cmdutil/output_test.go`.

The controller made the same move for the first of the two releases and released it as 1.0.0-beta.12.

## Goals / Non-Goals

**Goals:**

- The cli builds and passes its checks on library v1.0.0-beta.13.
- A user sees the same output, the same applied objects and the same exit codes.
- The specs name the library types that exist.

**Non-Goals:**

- The pin of the controller's install module and the CRDs embedded from it. The cascade bot moves them.
- Any new use of the JSON bytes in the cli, such as printing them without a decode.
- Any change to a command, a flag, a template or a workflow.

## Research & Decisions

### The build on the new pin

**Context**: The plan must name every file that changes, because the tree builds only when all of them have moved.
**Explored**: A trial on a plain copy of the tree, in `evidence/01-equal-output/README.md`. The pin was moved to v1.0.0-beta.13 with `go get` and `go mod tidy`.
**Options considered**:
1. Plan from a search of the names alone. It is fast, and it can miss a file.
2. Plan from a build on the new pin. It shows what the compiler refuses.
**Decision**: The plan rests on the build.
**Rationale**: With the five changed lines of `evidence/01-equal-output/trial.patch.txt`, in four files, `go build ./...` exits 0 on v1.0.0-beta.13. The pin move changed the library line of `go.mod` and the two library lines of `go.sum`, and nothing else. Two test packages then do not compile, `internal/workflow/render` and `internal/cmdutil`, and the search for the names found no other place.

### The bytes of a render

**Context**: The title has no `!`, so no printed byte, no applied object and no stored digest may change.
**Explored**: The same trial rendered four modules of the tree with a binary of each pin. The export and the digest of both library releases were read at their tags.
**Options considered**:
1. Golden files of rendered objects in the repo. They would change with every catalog release.
2. One compare now, and the same compare again on the built branch.
**Decision**: The build repeats the compare on the built branch against its base commit. No test holds rendered output.
**Rationale**: The standard output of the two binaries is equal for the four modules, 13 objects in all, and the JSON output of one of them is equal too. `opm module vet` prints the same lines with both. The cli reads only the decoded object of each exported entry. The library computes the render digest from the JSON of each entry, and that code changed in a comment only. The library's own check found the JSON equal on 248 objects.

### The failure of the export

**Context**: The library's export error changed. It held the place of the object, a resource and a step. It holds the place, the component, the transformer and the cause.
**Explored**: `exportAndDigest` in `internal/workflow/render/render.go`, and the export of library v1.0.0-beta.12.
**Options considered**:
1. Keep the exit code and the leading words, and pass the library's error on.
2. Give the failure the validation error code, because the kernel now makes the JSON.
**Decision**: The exit code and the leading words stay. The requirement of the spec is replaced, because its name said that the message names the resource.
**Rationale**: The cli reads no step today: every export failure is the general error code with the words `converting rendered resources`. The new export fails only on bytes that are no JSON, on JSON that is no object, and on a missing entry. The kernel makes the bytes itself, so no real render reaches the failure. A script that matched the old inner words `export resource` would miss the new words `export object`.

### The pin of the install module

**Context**: The cli holds a second pin of this road: the controller's install module, in `internal/controller/pin.go`, with the CRDs embedded from it. It is at module 0.2.0, which deploys controller v1.0.0-beta.11. Module 0.2.1 was released on 2026-12-14, after the first draft of this plan.
**Explored**: `.tasks/cascade/cascade.sh`, the release-pin gate and the rule of the required cluster check.
**Options considered**:
1. This pull request moves the library pin only. The bot's pull request moves the install module.
2. This pull request moves both, with `task -x deps:cascade`.
**Decision**: The library pin only.
**Rationale**: The cli builds with the install module pin as it is, and the release-pin gate passes: the pinned module and the controller version it names agree. The cascade task moves every pin that it may move on the day it runs, so the content of this pull request would depend on that day. A move of the install module touches `internal/controller/`, which adds the cluster check to a pull request about a library API. After this merge the bot's pull request holds that pin alone.

### The two tests that read the merged value

**Context**: Two tests of the render workflow read the field `replicas` of the value that the validation returned, to prove that the values of a source reached it.
**Explored**: The library's own tests of the changed method, and its plan.
**Options considered**:
1. The expected value goes in as one more values source.
2. The schema of the test pins the expected value.
3. The tests keep only the check that the validation passes.
**Decision**: One more source. Each of the two tests makes two calls: with a source that holds the expected value the validation passes, and with a source that holds another value it fails with a conflict.
**Rationale**: A schema that pins the value passes also when the source is missing. The second call is what proves that the source was read: a source that never reached the validation cannot conflict.

### The bot pull request

**Context**: open-platform-model/cli#422 stays open and red while this change is in work.
**Explored**: The cascade workflow of the repo.
**Decision**: This change does not touch the pull request, its branch or its labels.
**Rationale**: The cascade builds the bot's branch again from `main` at each run. After this merge the library pin is on `main`, so the pull request closes when nothing else is pending, and holds only the other pins when something is.

## Decisions

See `decisions.md`.

## The form in files

### The pin

```sh
go get github.com/open-platform-model/library@v1.0.0-beta.13
task tidy
```

These are the two commands that the cascade task runs for the library. The move MUST change only the library line of `go.mod` and the two library lines of `go.sum`. When `task tidy` moves another module, the build stops and reports.

### The render conversion

```go
// internal/workflow/render/render.go

exported, renderDigest, err := exportAndDigest(out.Compiled)

// exportAndDigest reads the render's objects with exactly one object.Export
// and computes the library's shared render digest over the same exported set.
func exportAndDigest(compiled []*kernel.Compiled) ([]object.Exported, string, error) {
	exported, err := object.Export(compiled)
	if err != nil {
		return nil, "", &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("converting rendered resources: %w", err)}
	}
	// the digest, as today
}
```

Data flow, unchanged but for the type between the first two steps:

```text
Kernel.Render -> []*kernel.Compiled (JSON bytes) -> object.Export -> []object.Exported
    -> Exported.Object: the printed YAML or JSON, and the objects that apply sends
    -> inventory.RenderDigest: the digest that apply stores
```

The refusal of duplicate identities already takes `out.Compiled` and does not change.

### The callers of the validation

```go
// internal/workflow/render/module.go
return k.ValidateConfigDetailed(configSchema, sources)

// internal/cmd/module/vet.go
if cfgErr := k.ValidateConfigDetailed(configSchema, sources); cfgErr != nil {
```

Error handling, exit codes and printed text do not change.

### The render-parity program

`tests/integration/render-parity/main.go` calls `object.Export(out.Compiled)`. Nothing else in the program changes.

### The tests

- `internal/workflow/render`: one helper builds a `*kernel.Compiled` from CUE source text. It compiles the text and puts the bytes of `cue.Value.MarshalJSON` on the compiled object, which is the call that the kernel uses. `digest_test.go` and `render_test.go` share it, and the helper that built `object.Resource` goes.
- The test of a failed export passes a compiled object whose JSON is a list. It expects the general error code, the words `converting rendered resources`, and the component and the transformer of the object in the message.
- The test of the export with the digest also expects that the exported objects stand in the order of the compiled objects.
- `TestResolveModuleValues_FallbackDebugValues` and `TestLoadValuesSources_InOrderWithFileOrigin` prove their value with two calls each, as the decision above says.
- `internal/cmdutil/output_test.go` and `internal/workflow/render/validation_test.go` take one result from the validation.

## Rollout

1. Library v1.0.0-beta.13 is released, so the build can start.
2. This pull request merges with the title `fix(deps): build the cli on library v1.0.0-beta.13`.
3. The cascade builds the bot's branch again. The install module 0.2.1 was released on 2026-12-14, so the bot's pull request holds that pin and its CRDs. It merges before the cli's release.
4. The cli releases 1.0.0-beta.16, with both pins. The owner decided that the next beta of the cli brings the CRDs without enhancement citations, so the release waits for the bot's pull request. The release-pin gate needs a docs bundle of library v1.0.0-beta.13, which the library's release publishes.
5. The cascade opens a pin pull request for the release tool in the catalog and in the controller.

## Risks / Trade-offs

- The words of a failed export change. Mitigation: the exit code and the leading words stay, and no real render reaches the failure.
- The compare of the output is one run on four small modules. Mitigation: the build repeats it on the built branch, and the render-parity program and the cluster tests of CI render through the same code.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| Library pin | The test suite and the checks of the repo on the new pin, and the release-pin gate on the release pull request | A pin that does not compile, a second module that moved, a pin with no docs bundle | Nothing of its own: a pin has no behaviour | The Go module proxy |
| Render conversion | `exportAndDigest` and `refuseDuplicateIdentities` of `internal/workflow/render` | A wrong order of the objects, a digest that is not the library's, a wrong exit code or wrong words for a failed export, a duplicate that passes | A render of a real module, which needs a registry | none |
| Callers of the values validation | `loadValuesSources`, `ResolveModuleValues` and `validateValuesFiles` of `internal/workflow/render`, and `PrintValidationError` of `internal/cmdutil` | Values of a source that do not reach the validation, a changed print of a validation error | The exit code of `opm module vet`, which the e2e suite covers | none |
| Render-parity program | The program itself, in the fixtures job of each pull request | A digest of a local render that differs from the digest of a render from the registry | Nothing on the build machine: the program needs a seeded registry | A job-local registry and GHCR |
| Output bytes across the two library releases | Not proven by a test | Nothing | Golden files of rendered objects change with every catalog release, so a test would fail for another reason than the one it names. One compare stands in its place, in `evidence/01-equal-output/README.md`, and the build repeats it | none |
| Library types in the cli | The lint rule that refuses the retired package paths, as today | A copy of the object type under the old import paths | A copy under a new path | none |

## Interface sheet

Settled at Program design.

### Render conversion

- Names: `exportAndDigest(compiled []*kernel.Compiled) ([]object.Exported, string, error)` in `internal/workflow/render`. It is package-internal, and the render workflow is its one caller.
- A caller must know: the input is the list of the render result, in render order. The results are the exported objects in the same order and the render digest of that set, `sha256:` and 64 hex digits. The error is an exit error with the general error code; its message starts with `converting rendered resources` and holds the library's export error, which names the place, the component and the transformer of the object.
- It hides: that the library decodes the JSON, and how the digest is computed.

### Callers of the values validation

- Names: `validateValuesFiles`, `loadValuesSources` and `ResolveModuleValues` in `internal/workflow/render`; `PrintValidationError` in `internal/cmdutil`; the command `opm module vet [path] [-f values.cue]`.
- A caller must know: nothing new. The validation passes or returns the error that the existing scenarios of the specs `mod-vet` and `validation-output` describe, with the validation error code. No caller receives a merged value.
- It hides: that the kernel merges the sources before it validates.

### Render-parity program

- Names: `go run tests/integration/render-parity/main.go`, with `OPM_ITEST_RENDER_PARITY=1` to fail in place of a skip when the registry does not serve the fixture.
- A caller must know: exit 0 means that the two digests are equal or that the check was skipped; exit 1 means a failure, with a line that starts with `FAIL:` on standard error. The existing scenarios of the specs `kernel-render` and `pr-workflow` describe both, and this change alters neither.
- It hides: the two ways in which it loads the module.

## Libraries

Settled at Program design.

- Go module `github.com/open-platform-model/library`, version `v1.0.0-beta.13` (was `v1.0.0-beta.11`), known. Not checked: it is OPM's own module.

## Docs

Settled at Slices and tests.

### New

none

### Changed

none

### Retired

none

### Removed

none

No doc of the repo names the removed API. The two specs change through their deltas.

## Slices

### S1: The cli builds on library 1.0.0-beta.13

Delivers: The digest and the apply objects come from one export; The export takes the compiled objects of the render result; The render digest is the library's; A failed export names the component and the transformer; The CLI uses the library packages for objects, labels and order; External tool imports pkg/core; External tool imports pkg/resourceorder
Seam: Render conversion; Callers of the values validation
May affect: internal/workflow/render/digest_test.go; internal/workflow/render/render_test.go; internal/workflow/render/module_test.go; internal/workflow/render/validation_test.go; internal/cmdutil/output_test.go
Depends on: none
Done when: `go build ./...`, `task lint` and `task test:unit` exit 0 with library v1.0.0-beta.13 in `go.mod`, and `go vet tests/integration/render-parity/main.go` exits 0.
Evidence: `evidence/01-equal-output/README.md` (the output of four modules is equal on the old and on the new library release); `evidence/01-equal-output/trial.patch.txt` (the lines that make the tree build on v1.0.0-beta.13)
