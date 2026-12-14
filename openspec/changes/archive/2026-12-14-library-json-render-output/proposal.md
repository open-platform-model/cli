# Proposal

## Why

The cli pins library 1.0.0-beta.11 and does not build on a newer one. Library 1.0.0-beta.12 gives each rendered object as JSON bytes and removes the wrapper type of its Kubernetes tier. Library 1.0.0-beta.13 makes `Kernel.ValidateConfigDetailed` return only an error. The cascade bot moved the pin in open-platform-model/cli#422, and that pull request cannot build, because the bot moves pins and changes no code.

## What Changes

- The Go pin of `github.com/open-platform-model/library` moves from v1.0.0-beta.11 to v1.0.0-beta.13, in `go.mod` and `go.sum`. No other pin moves.
- The render workflow passes the kernel's compiled objects to the library's export. It no longer wraps them, because the wrapper is gone.
- The two callers of `Kernel.ValidateConfigDetailed`, in `opm module vet` and in the render workflow, take one result. Both dropped the merged value before.
- The render-parity program of the integration tests calls the export the same way.
- The tests of the render workflow build their compiled objects with JSON, and the two tests that read a field of the merged value prove their fact through the validation.
- Two specs say the names of the library types that exist now.

A user sees no change. The printed YAML and JSON, the applied objects, the render digest, the inventory and every exit code stay as they are. One error text has other words: when the read of a rendered object fails, the message names the component and the transformer of the object, where it named the resource and a step. No real render reaches that failure. The exit code stays the general error code.

SemVer class: PATCH. The change ships a pin and no new behaviour. Before GA it ships as the next beta, 1.0.0-beta.16.

Tracked on open-platform-model/.github#38.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `resource-conversion`: the cli passes the kernel's compiled objects to the one export with no wrapper, and a failed export names the component and the transformer of the object.
- `pkg-types`: the type of a rendered object in the library's Kubernetes tier is `Exported`, where the spec named `Resource`.

## Impact

- Packages: `internal/workflow/render`, `internal/cmd/module`, `internal/cmdutil` (tests only), `tests/integration/render-parity`.
- Commands: `opm module build`, `opm module apply`, `opm instance build`, `opm instance apply` and `opm module vet` run the changed code, with the same results.
- Dependencies: library v1.0.0-beta.13, which is published.
- The pin of the controller's install module in `internal/controller/pin.go`, and the CRDs embedded from it, do not change here. The cascade bot moves them in its own pull request.
- open-platform-model/cli#422: this change touches neither the pull request nor its branch. After the merge, the next cascade run builds the bot's branch again from `main`. The library pin is then no part of it. The pull request closes when no other pin is pending, and holds only the other pins when one is.
- Downstream: the catalog and the controller pin the cli as their release tool, so the cascade opens a pin pull request in each after the cli's release.
