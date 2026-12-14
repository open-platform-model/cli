# The cli prints the same bytes on the old and on the new library release

A runnable check, made on 2026-12-14, before the plan was committed. It is one run on one day and
no test of the repo.

## The question

Library 1.0.0-beta.12 gives each rendered object as the JSON that the kernel made, and the
Kubernetes tier no longer exports from CUE. Library 1.0.0-beta.13 makes
`Kernel.ValidateConfigDetailed` return only an error. Does a user of the cli see another output?

## What ran

1. The `opm` binary was built from `origin/main` at `c8d62cc8` (library 1.0.0-beta.11). This is
   the base binary.
2. A plain copy of the same tree was made outside the repo. In the copy,
   `go get github.com/open-platform-model/library@v1.0.0-beta.13` and `go mod tidy` moved the
   pin. `go.mod` changed in the library line only, and `go.sum` in the two library lines only.
3. The copy got the edit in `trial.patch.txt`: five lines in four files. After it,
   `go build ./...` exits 0, and `go vet` of the render-parity program exits 0. This is the trial
   binary. No test file was changed, so two test packages of the copy do not compile:
   `internal/workflow/render` and `internal/cmdutil`. That is the work of the build.
4. Each binary ran `opm module build <module> --name cmp-<module>` on four modules of the tree,
   with a fresh home folder that holds only the default config: the podinfo fixture under
   `tests/fixtures/modules/` and the three template modules under `templates/`. The platform of
   each render is the one that the cli generates from the module's own pins (catalog 4.9.0).
5. Each binary ran `opm module vet` on the podinfo fixture.

The same compare ran first on library 1.0.0-beta.12, before 1.0.0-beta.13 was published, with
the three lines of the patch that the first release needs. Its result was the same.

## The result

The standard output of the two binaries is equal for each module: 13 objects in all.

| Module | Objects | Bytes | sha256 of the YAML, both binaries |
| --- | --- | --- | --- |
| podinfo fixture | 2 | 2769 | `55be8da1f32a4f50a0af20970ec24126aa1aa04f103bd1ad27164977091f975b` |
| `templates/minimal` | 1 | 1483 | `1835addf1f60913bde39c410ec904da65ca04bf7cbbae3a5bf7a22d28da8f985` |
| `templates/standard` | 2 | 2440 | `9d1f24c94a2f7309711572762078a7eaa609aa2fa09045109903e6fab3c6d65e` |
| `templates/advanced` | 8 | 10314 | `6ad5252984f0d28013782cb5e60c796a4320e89efb303d7b01b34df1128e24f7` |

The JSON output of `templates/advanced` (`-o json`) is equal too. The log lines on standard
error differ in the clock time and in the path of the home folder only. `opm module vet` exits 0
with both binaries and prints the same lines.

## What it does not show

- The render digest that `apply` stores was not read. The library computes it from the JSON of
  each exported object, and its code changed in a comment only between 1.0.0-beta.11 and
  1.0.0-beta.12. The library's own check found that JSON equal byte for byte on 248 objects.
- No cluster ran: apply, the inventory and the embedded controller were not exercised.
- The four modules are small. A module with a number that has many digits, or with a very large
  object, was not rendered here; the library's check covers number literals.
- No values file with an error was given to `opm module vet`, so the print of a validation error
  was not compared.
