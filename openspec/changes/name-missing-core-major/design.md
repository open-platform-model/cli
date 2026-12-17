# Design

## Context

The cli renders on core major 1. A module command (`opm module vet`, `opm module build`, `opm module apply`, and `opm controller install` for the controller's own module) acquires the module and asks the kernel for a synthetic instance of it. The kernel makes a small package inside a staged copy of the module, which imports core at the major of the kernel. When the dependency list of the module holds no core at that major, the import cannot resolve and the build of the package fails.

Since library 1.0.0-beta.14 the kernel explains that failure. `Kernel.SynthesizeInstance` wraps the load failure in a `*liberrors.ModuleCoreMissingError`, whose message names the module, the core package of the kernel, the core paths that the module lists and the two ways to mend the module, and ends with the text of the load failure.

The cli prints none of it. Every failure of a module render goes to one function, `printValidationError` in `internal/workflow/render`. It knows some typed errors of the library and prints them in their own form. Every other error goes to the shared funnel `PrintValidationError` of `internal/cmdutil`, which looks for CUE errors with a source position anywhere in the error chain and prints only those, grouped by message. The load failure inside the missing-core error is such a CUE error, so the output is "import failed" and the position `instance.cue:4:2`, a place in the package that the kernel made.

## Goals / Non-Goals

**Goals:**

- A module command prints the kernel's plain message when the kernel refuses a module for a missing core major.
- The exit code, and every other print of a failed render, stay as they are.

**Non-Goals:**

- A plain message in the instance commands for an instance package on another core major. The library gives no typed error there.
- A rule for the read of the core major of a published release that lists two core majors.
- The example version of `web_app` in the help and the README.
- A new hint, a new flag or a new exit code.

## Research & Decisions

### Where the message is lost

**Context**: The fix belongs where the fault is. The repo rule says that a gap in structure is a defect of the library, and a gap in presentation is the cli's.
**Explored**: A run of the released cli 1.0.0-beta.17 on a copy of `web_app` 1.0.6, and a read of the chain that the kernel returns. `evidence/01-print-after-fix/README.md` holds the run.
**Options considered**:
1. The library returns too little. Refuted: the chain holds the typed error with every fact in its fields and its message.
2. The cli drops it in the print. Confirmed: the shared funnel prints only the CUE errors of the chain.
**Decision**: The fault is in the cli's presentation, and the fix is in the cli.
**Rationale**: The structure is there. Only the print is missing.

### The form of the print

**Context**: The message of the typed error ends with the load failure, which is long and names a file inside a staged copy of the module.
**Explored**: A trial build that prints the typed error whole, in `evidence/01-print-after-fix/after.txt`.
**Options considered**:
1. The whole message of the typed error on one line. No text of an error is read. The line is long.
2. The message cut before the load failure, with the load failure as details. A shorter line, but the cut reads the text of an error, which the spec `errors-domain` allows in three listed cases only.
3. Words of the cli, made from the fields of the error. The cli and the controller would then name one fault in different words.
**Decision**: Option 1.
**Rationale**: The type alone decides the print, as it does for the skew refusal and the older-core refusal. A shorter line needs an accessor from the library, which is a later change of the library.

### A test with a real kernel and no registry

**Context**: A test of the whole path needs a module that the kernel refuses for a missing core major. A module of the core 2 line needs the registry, and it would put a core 2 pin into a repo that holds none.
**Explored**: A module directory with no dependency at all: one module file and one package file that states the kind and the metadata of a module by hand. `evidence/01-print-after-fix/no-registry.txt` holds a run with a registry address that refuses every connection, an empty cache and an empty home.
**Options considered**:
1. A fixture that pins core 2. It names the listed core path in the output, and it needs the registry.
2. A module with no dependency, written by the test. It needs no registry, and its message has no "it lists" part.
**Decision**: Option 2 for the test of the whole path. The form with a listed core path is tested at the print, with an error value that the test makes.
**Rationale**: The two tests together cover what a core 2 fixture would cover, with no registry and no core 2 pin in the tree.

### The print of the catalog pairing error

**Context**: The library's other error of the same release, for a catalog on another core major than its platform, must print as before.
**Explored**: A module on core 1 with the catalog set back to 4.8.0, rendered with the released cli and with the trial build. `evidence/01-print-after-fix/pairing-unchanged.txt`.
**Decision**: No change. Both binaries print the same text.
**Rationale**: That error travels inside the kernel's render error, whose cause the cli prints whole, in a case that stands before the new one.

## Decisions

See `decisions.md`.

## The form in files

### The print

`internal/workflow/render/validation.go`, in `printValidationError`, after the case of the older-core refusal:

```go
var missingCore *liberrors.ModuleCoreMissingError
if errors.As(err, &missingCore) {
	output.Error(fmt.Sprintf("%s: %s", renderFailedMsg, missingCore))
	return
}
```

The print takes the typed error and not the whole chain, so the line does not start with the name of a kernel verb. The doc comment of the function MUST name the new case beside the others.

Data flow of a module command:

```text
command -> FromModule -> Kernel.AcquireModuleFromDir / AcquireModuleFromRegistry
                      -> Kernel.SynthesizeInstance  --error-->  printValidationError
                                                                  -> typed case: one error line
                      <- ExitError{Code: 2, Printed: true}
```

### Errors and exit codes

- The kernel's missing-core refusal: the command prints `render failed: <the library's message>` on the log stream and exits 2. `FromModule` returns the exit error as today; this change does not touch that line.
- Every other failure of the synthesis keeps its print: a values failure with source positions still prints as the grouped form.
- Exit codes of the module commands stay: 0 ok, 1 general, 2 validation, 3 connectivity, 4 permission, 5 not found.

Example output of `opm module build <dir>` for a module with no dependency, on one line (broken here for the page):

```text
INFO Building synthetic instance "no-core-debug" for module "no_core"
ERRO render failed: module example.com/modules/no_core@v0 lists no opmodel.dev/core@v1 in its
dependencies, and the kernel makes an instance on opmodel.dev/core@v1: pin a release of a catalog
that is built on opmodel.dev/core@v1, or add opmodel.dev/core@v1 to the dependencies of the
module: instance synthesis: loading instance package from <dir> (./opm-synth-instance): import
failed: <dir>/opm-synth-instance/instance.cue:4:2: cannot find package "opmodel.dev/core@v1":
cannot find module providing package opmodel.dev/core@v1
```

### The tests

- `internal/workflow/render/validation_test.go`: a test of the print with a `*liberrors.ModuleCoreMissingError` that the test makes. Its `Listed` holds `opmodel.dev/core@v2`, and its `Err` is a CUE error with a source position, so that the grouped form would take it without the new case.
- `internal/workflow/render/module_test.go`: a test that writes a module with no dependency into a temporary folder and calls `FromModule`. It reads the returned exit error and the log stream. It has no skip for a missing registry.

## Rollout

The change merges as one pull request and releases as cli 1.0.0-beta.18. After the release the cascade opens a pin pull request for the release tool in the catalog and in the controller.

## Risks / Trade-offs

- The printed line is long, and its end names a file inside a staged copy of the module. Mitigation: the start of the line holds the cause and the two actions, and the end is the load failure as the library gives it.
- The two actions in the message are actions of the author of the module. A user of a published module of another author can follow neither. Mitigation: the message names the core major of the module and of the kernel, which tells that user to take another release of the module or of the cli.
- The instance commands still hide the cause for an instance package on another core major. Mitigation: none in this change; the library must name the cause first.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| Print of a failed render | `printValidationError` of `internal/workflow/render`, called with a missing-core error that the test makes; the test reads the log stream and the details stream | A message that is cut or reworded, a missing core path, a grouped block in place of the message | That the kernel gives this error for a real module, and the exit code | none |
| Module render | `FromModule` of `internal/workflow/render`, called with a module that the test writes with no dependency; the test reads the returned error and the log stream | A kernel error that does not reach the print, a wrong exit code, an error that is not marked as printed | The form of the message for a module that lists another core major, which needs a core 2 pin and the registry | none: the kernel runs for real and no registry is read |

## Interface sheet

Settled at Program design.

### Print of a failed render

- Names: `printValidationError(err error)` in `internal/workflow/render`. It is package-internal, and the render workflow is its one caller.
- A caller must know: an error chain that holds a `*liberrors.ModuleCoreMissingError` prints one error line on the log stream, `render failed: ` and the message of that error, and nothing on the details stream. The case is read after the kernel's render error, the skew refusal and the older-core refusal, and before the duplicate identities and the shared funnel. Every other error prints as before.
- It hides: which typed case matched, and the shared funnel behind the last case.

### Module render

- Names: `FromModule(ctx context.Context, opts ModuleOpts) (*Result, error)` in `internal/workflow/render`; the commands `opm module vet [path]`, `opm module build [path]`, `opm module apply [path]` and `opm controller install`.
- A caller must know: for a module whose dependency list holds no core at the major of the kernel, the result is nil and the error is an exit error with the validation code 2, marked as printed, whose chain holds the `*liberrors.ModuleCoreMissingError`. The refusal comes before the platform is resolved, so no cluster and no platform is read. Exit codes: 0 ok, 2 for this refusal and every other validation failure; the other codes are unchanged.
- It hides: the staged copy of the module, the package that the kernel makes in it, and the print.

## Libraries

Settled at Program design.

none

## Docs

Settled at Slices and tests.

### New

- A reader of `references/render-path.md` must learn that a module with no core at the major of the kernel is refused before the render, with the library's message and exit code 2. It goes in the section on skew and the core floor.

### Changed

none

### Retired

none

### Removed

none

No page of `docs/site/`, and neither the README nor the quickstart, names the old text of this failure.

## Slices

### S1: The module commands name the missing core major

Delivers: A module with no core dependency is refused with the library message; The message names the core paths that the module lists
Seam: Print of a failed render; Module render
May affect: internal/workflow/render/validation_test.go; internal/workflow/render/module_test.go
Depends on: none
Done when: `task test:unit` exits 0, and the two new tests of `internal/workflow/render` pass with no registry.
Evidence: `evidence/01-print-after-fix/README.md` (the print before and after on a real module, the unchanged print of the pairing error, and a run with no registry); `evidence/01-print-after-fix/trial.patch.txt` (the five lines of the trial)
