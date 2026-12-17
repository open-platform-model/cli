# Design

## Context

The cli renders on core major 1. A module command (`opm module vet`, `opm module build`, `opm module apply`, and `opm controller install` for the controller's own module) acquires the module and asks the kernel for a synthetic instance of it. The kernel makes a small package inside a staged copy of the module, which imports core at the major of the kernel. When the dependency list of the module holds no core at that major, the import cannot resolve and the build of the package fails.

Since library 1.0.0-beta.14 the kernel explains that failure. `Kernel.SynthesizeInstance` wraps the load failure in a `*liberrors.ModuleCoreMissingError`, whose message names the module, the core package of the kernel, the core paths that the module lists and the two ways to mend the module, and ends with the text of the load failure.

The cli prints none of it. Every failure of a module render goes to one function, `printValidationError` in `internal/workflow/render`. It knows some typed errors of the library and prints them in their own form. Every other error goes to the shared funnel `PrintValidationError` of `internal/cmdutil`, which looks for CUE errors with a source position anywhere in the error chain and prints only those, grouped by message. The load failure inside the missing-core error is such a CUE error, so the output is "import failed" and the position `instance.cue:4:2`, a place in the package that the kernel made.

A second fault is in the published-module resolution. With no `--version`, the cli walks the majors of a module from the highest down and takes the first whose newest release is on the core major of the cli. It reads that core major in `internal/modref`, with a range over the dependencies of the release's module file, which is a Go map: the first core entry that the range gives is the answer. For a release that lists core at two majors the answer differs between runs. `opm instance init` reads the core pin of the selected release with a second copy of the same loop, in `internal/cmd/instance`.

## Goals / Non-Goals

**Goals:**

- A module command prints the kernel's plain message when the kernel refuses a module for a missing core major.
- The exit code, and every other print of a failed render, stay as they are.
- With no `--version`, a release that lists core at several majors resolves the same in every run: it counts as built on each core major that it lists.
- `opm instance init` writes the same core import and core pin in every run.

**Non-Goals:**

- A plain message in the instance commands for an instance package on another core major. The library gives no typed error there.
- A change for a release that lists one core major. Each resolves as before.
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

### The read of the core major of a release

**Context**: The walk with no `--version` must know on which core major a release is built. The owner's rule: a release counts as built on a core major when its dependency list holds core at that major.
**Explored**: The loop of the read, run 1000 times over a dependency list with core at major 1 and at major 2, in `evidence/02-core-major-read/README.md`: about 870 answers of major 1 and about 130 of major 2. A read of every loop of non-test code over the dependencies of a module file: two take the first core entry (the walk and the core pin of `opm instance init`); the others compare every entry, sort their result or read core by its key.
**Options considered**:
1. Each of the two loops gets an order rule of its own. Two readers of one fact can drift apart.
2. One reader returns the core majors that a module file lists, lowest first, and both callers decide with that list.
**Decision**: Option 2.
**Rationale**: The fault was two copies of one loop. A sorted list of the listed majors gives the walk its membership test and its skip reason, and gives `opm instance init` its pick.

### The core of an instance package for a release with two core majors

**Context**: `opm instance init` writes the core major of the selected release into the import line and the core pin of the new package. With two listed core majors it must take one.
**Explored**: A run of the released cli on a module that lists core at major 1 and at major 2, in `evidence/04-module-with-two-core-majors/README.md`. The module renders, and an instance package around it builds with equal output whether it imports core at major 1 or at major 2.
**Options considered**:
1. The core major of the cli when the release lists it, and otherwise the highest listed major.
2. Always the highest listed major. A cli on core 1 would then write a package on core 2 for a release that it selected because it lists core 1.
3. No change in `opm instance init`. The written files would still differ between runs.
**Decision**: Option 1.
**Rationale**: The walk selects the release because it lists the core major of the cli, so the package stands on that major. Both packages build, so this is a fix for equal files in every run and not for a failure.

### A test that does not rest on chance

**Context**: The fault shows in a part of the runs, about one in eight in the measurement of the loop. A test that repeats a random read can pass on a wrong reader.
**Options considered**:
1. Repeat the read many times and expect one answer.
2. Give the reader its input in a set order, in two orders, and expect one answer.
**Decision**: Option 2 for the reader. The test of the walk goes through a real module file, whose dependencies are a map, so its test function also holds the case of the skip reason: the old read names one core major there, in every run.
**Rationale**: A given order fails a reader that follows it in every run, and the failure says what is wrong.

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

### The reader of the core majors

`internal/modref/core.go`, a new file:

```go
// CoreMajors returns the majors of opmodel.dev/core among the dependency
// paths of a module file, lowest first. The order of depPaths never changes
// the result.
func CoreMajors(depPaths iter.Seq[string]) []string
```

A path counts when its part before the `@` is exactly `opmodel.dev/core`. The result is sorted with the version order that the package already uses for majors, so `v10` stands after `v2`. A module file with no core gives an empty result. A caller passes `maps.Keys(mf.Deps)`.

### The walk

`internal/modref/resolve.go`. The function that read one core major of a release returns the list of `CoreMajors`, and holds no loop of its own over the dependencies. The walk decides with the list:

```go
switch {
case len(listed) == 0:
	// skipped: "declares no opmodel.dev/core dependency", as today
case slices.Contains(listed, req.CoreMajor):
	// selected
default:
	// skipped: "requires core " + strings.Join(listed, " or ")
}
```

For a release with one core major the reason is `requires core v2`, word for word as today.

### The core pin of instance init

`internal/cmd/instance/init.go`. A new function holds the pick, and the function that fetches the module file calls it with the core major of the cli:

```go
// corePinOf picks the core of an instance package from the module file of
// the selected release: the core major of the cli when the file lists it,
// else the highest core major that it lists.
func corePinOf(mf *modfile.File, mv module.Version, cliMajor string) (module.Version, error)
```

It reads the listed majors with `modref.CoreMajors`, and reads the version of the picked major by its key in the dependencies. A module file with no core gives the refusal of today, with the same headline and action. `corePin` keeps the fetch and its connectivity error.

Data flow of the read:

```text
module build / module apply (no --version) -> modref.Resolve -> walk -> CoreMajors(keys of the module file)
instance init -> modref.Resolve -> walk -> CoreMajors
              -> corePin -> corePinOf -> CoreMajors -> instinit.Render (import line, core pin)
```

`opm controller install` always resolves with a pin or a selector, so it never runs the walk.

### Errors and exit codes

- A release with several core majors adds no error and no exit code. The two skip reasons of the walk and the refusal of `opm instance init` for a release with no core keep their texts; only a release that lists several core majors, none of them the cli's, gets the longer reason.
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
- `internal/modref/core_test.go`, new: tests of `CoreMajors` with the same dependency paths in two orders, with four core majors in a mixed order (`v10` among them), and with no core path.
- `internal/modref/resolve_test.go`: one test function for a release with several core majors, over the in-memory registry of the package's tests. It resolves one release that lists core at major 1 and at major 2 for a cli on each of the two, and it holds the case of the skip reason for a release that lists core at major 2 and at major 3. The helper that writes the module files of that registry, in `internal/modref/registry_test.go`, learns to write more than one core major; its rows of today stay as they are.
- `internal/cmd/instance/init_core_test.go`, new: tests of `corePinOf` with module files that the test parses from text, for a cli on each listed major, on none of them, for one core major and for no core.
- The four scenarios that the two changed requirements of the published-module resolution keep are covered by the tests of today in `internal/modref/resolve_test.go`, which stay as they are and stay green. Slice 2 writes no new test for them.

## Rollout

The change merges as one pull request and releases as cli 1.0.0-beta.18. After the release the cascade opens a pin pull request for the release tool in the catalog and in the controller.

## Risks / Trade-offs

- The printed line is long, and its end names a file inside a staged copy of the module. Mitigation: the start of the line holds the cause and the two actions, and the end is the load failure as the library gives it.
- The two actions in the message are actions of the author of the module. A user of a published module of another author can follow neither. Mitigation: the message names the core major of the module and of the kernel, which tells that user to take another release of the module or of the cli.
- The instance commands still hide the cause for an instance package on another core major. Mitigation: none in this change; the library must name the cause first.
- The change found no published release that lists two core majors, so the new pick of the walk and of `opm instance init` was run only in tests. Mitigation: the walk is tested through a real module file from the in-memory registry, and `evidence/04-module-with-two-core-majors/README.md` shows that the released cli renders such a module.
- A cli on core 1 now takes a release that lists core 1 and core 2, where it skipped it in a part of the runs. Mitigation: that is the owner's rule, and the kernel renders such a module.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| Print of a failed render | `printValidationError` of `internal/workflow/render`, called with a missing-core error that the test makes; the test reads the log stream and the details stream | A message that is cut or reworded, a missing core path, a grouped block in place of the message | That the kernel gives this error for a real module, and the exit code | none |
| Module render | `FromModule` of `internal/workflow/render`, called with a module that the test writes with no dependency; the test reads the returned error and the log stream | A kernel error that does not reach the print, a wrong exit code, an error that is not marked as printed | The form of the message for a module that lists another core major, which needs a core 2 pin and the registry | none: the kernel runs for real and no registry is read |
| Reader of the core majors | `CoreMajors` of `internal/modref`, called with the same dependency paths in two orders | A result that follows the order of its input, a sort by text that puts `v10` before `v2`, a path that only starts like the core path | That the walk and `opm instance init` use the reader | none |
| Walk with no version | `Resolve` of `internal/modref`, over the in-memory registry of the package's tests, which serves a release whose module file lists core at two majors | A release with two core majors that a cli on one of them does not take, a skip reason that names one core major only | The report line of a command, and a real registry | The registry is the in-memory fake that the tests of the package use today |
| Core pin of instance init | `corePinOf` of `internal/cmd/instance`, called with a module file that the test parses and a core major of the cli | A package on the other core major, a wrong version for the picked major, a release with no core that is not refused | The files that a real run of `opm instance init` writes for a release with two core majors: the change found no published release that lists two | none |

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

### Reader of the core majors

- Names: `CoreMajors(depPaths iter.Seq[string]) []string` in `internal/modref`.
- A caller must know: it gives the dependency paths of a module file, each with its major (`opmodel.dev/core@v1`), in any order. It gets the majors of `opmodel.dev/core` among them (`v1`, `v2`), lowest first by version order, each once, and an empty result when no path is core. The same paths in another order give the same result. It returns no error.
- It hides: how a path is matched and how the majors are sorted.

### Walk with no version

- Names: `Resolve(ctx context.Context, src Source, req Request) (*Resolution, error)` in `internal/modref`, with an empty selector; the commands `opm module build <path>`, `opm module apply <path>` and `opm instance init <name> <path>` with no `--version`.
- A caller must know: the walk goes from the highest major down and takes the newest release of each. A release is selected when its module file lists core at `req.CoreMajor`, whatever other core major it lists. A major is skipped with the reason `declares no opmodel.dev/core dependency` when the release lists no core, and with `requires core ` and the listed core majors, lowest first and joined by ` or `, when it lists core only at other majors. When every major is skipped, the error is a refusal that lists each major with its reason, and the command exits 2. The result is the same in every run.
- It hides: the read of the module file and the reader of the core majors.

### Core pin of instance init

- Names: `corePinOf(mf *modfile.File, mv module.Version, cliMajor string) (module.Version, error)` in `internal/cmd/instance`. It is package-internal, and the function that fetches the module file is its one caller.
- A caller must know: the result is `opmodel.dev/core` at `cliMajor` when the module file lists it, and otherwise at the highest core major that the file lists, each at the version that the file lists for that major. A module file with no core gives a `*modref.RefusalError` whose headline names `mv` and says that it declares no `opmodel.dev/core` dependency. The result is the same in every run.
- It hides: the reader of the core majors and the lookup of the version.

## Libraries

Settled at Program design.

none

## Docs

Settled at Slices and tests.

### New

- A reader of `references/render-path.md` must learn that a module with no core at the major of the kernel is refused before the render, with the library's message and exit code 2. It goes in the section on skew and the core floor.

### Changed

- `GLOSSARY.md`, the entry "Core-compatible walk": a release counts as built on each core major that it lists.

### Retired

none

### Removed

none

No page of `docs/site/`, and neither the README nor the quickstart, names the old text of this failure.

The read of the core major changes one doc, the glossary entry above. The README and the help of the commands say that no `--version` takes the newest release of the highest major built on this CLI's core, which stays true: a release is built on each core major that it lists.

## Slices

### S1: The module commands name the missing core major

Delivers: A module with no core dependency is refused with the library message; The message names the core paths that the module lists
Seam: Print of a failed render; Module render
May affect: internal/workflow/render/validation_test.go; internal/workflow/render/module_test.go
Depends on: none
Done when: `task test:unit` exits 0, and the two new tests of `internal/workflow/render` pass with no registry.
Evidence: `evidence/01-print-after-fix/README.md` (the print before and after on a real module, the unchanged print of the pairing error, and a run with no registry); `evidence/01-print-after-fix/trial.patch.txt` (the five lines of the trial)

### S2: A release with several core majors resolves the same in every run

Delivers: A release that lists core at two majors is selected by a CLI on either major; The skip reason names every core major that the release lists; The release lists the core major of the CLI and another one; The release lists two core majors and neither is the core major of the CLI; A release with one core major keeps its core; A release with no core dependency is refused
Seam: Reader of the core majors; Walk with no version; Core pin of instance init
May affect: internal/modref/resolve_test.go; internal/modref/registry_test.go
Depends on: none
Done when: `task test:unit` exits 0, and the new tests of `internal/modref` and `internal/cmd/instance` pass with no registry but the in-memory one of the tests.
Evidence: `evidence/02-core-major-read/README.md` (the read of today answers major 1 or major 2 for one release); `evidence/04-module-with-two-core-majors/README.md` (the released cli renders a module that lists two core majors, and a package on either core major builds)
