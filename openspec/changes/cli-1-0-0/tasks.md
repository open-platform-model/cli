# Tasks

## 1. The controller module row names the major of the pin

Seam: `.tasks/cascade/pins.sh WORKTREE` on a sandbox copy of the tree with a set `PinnedModuleVersion`; `task -x deps:cascade:title` and `task -x deps:cascade:body` on a sandbox copy
Evidence: none

- [x] 1.1 `.tasks/cascade/test.sh`: add the offline check "pins.sh module major". A `0.2.3` pin gives only an `@v0` module row, and a `1.0.0` pin gives only an `@v1` module row. It covers the scenario "The module row names the major of the pin".
- [x] 1.2 `.tasks/cascade/test.sh`: read the module key from the tree's pin. S16 moves the pin in the tree's major, and S17 starts from an unpublished version in the tree's major. `.tasks/cascade/testdata/s1-calls.txt` names `opmodel.dev/modules/opm_controller@v1`. It covers the scenario "A module-only pin move is reported".
- [x] 1.3 `.tasks/cascade/pins.sh`: name the module row at the major of `PinnedModuleVersion`. `.tasks/cascade/cascade.sh`: set the module key from `PinnedModuleVersion` before the resolver call.
- [x] 1.4 `task controller:pin VERSION=1.0.0`. Verify: only `internal/controller/pin.go` and the manifests under `internal/controller/crds/` change, and `go run ./hack/controller-pin --check` passes.
- [x] 1.5 `internal/cmd/controller/install.go`: the help of `--version` and the example name a `1.y.z` pin and the major `v1`.
- [x] 1.6 Gates: `task check:commit` and `task test:unit` pass; `CASCADE_TEST_SET=offline task -x deps:cascade:test` passes.

## 2. The cli releases on the stable line

Seam: `release-please-config.json`, package `.`, as release-please reads it
Evidence: none

- [x] 2.1 `release-please-config.json`: set `prerelease` to `false` on the package `.`. Change nothing else. It covers the scenarios "The first release after the beta line is 1.0.0", "A fix raises the patch", "A feature raises the minor" and "Breaking change marked in the title".
- [x] 2.2 The docs of the release line: `AGENTS.md`, `references/release-line.md` (the stable line, breaking changes, and the beta line as history up to `v1.0.0`), `references/commit-types.md`, the comment in `.goreleaser.yml` and the writer comment in `docs/site/extending/publish-a-catalog.md`.
- [x] 2.3 Gates: `task check:commit` and `task test:unit` pass; `task docs:bundle:check` passes.
