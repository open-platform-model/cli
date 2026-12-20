# Tasks

## 1. The instance-file render takes a runtime-name chooser

Seam: `render.FromInstanceFile` on an offline fixture instance, with a chooser stub; the rendered objects' managed-by label
Evidence: none

- [x] 1.1 Add tests in `internal/workflow/render/` for scenario "A render with a chosen runtime name stamps that name": a chooser that returns `opmlabels.ManagedByController` gives that label on every rendered object; a nil chooser keeps `opmlabels.ManagedByCLI` (scenario "Runtime identity stays in sync with Go constant"); a chooser error fails the render as a general error. Verify with `task test:run TEST=<names>`.
- [x] 1.2 Add the optional `RuntimeName func(ctx context.Context, name, namespace string) (string, error)` field to `render.InstanceFileOpts`. `FromInstanceFile` calls it after the acquire and the namespace check, before the platform is resolved, and `newRenderInput` passes the chosen name to the kernel; nil keeps `RuntimeName`. Verify with the tests of 1.1 and `task test:unit`.
- [x] 1.3 Run `task check:commit` and `task test`; both pass.

## 2. opm instance diff renders a controller-owned instance as the controller

Seam: the diff's runtime-name function and `executeInstanceDiff` against the fake dynamic client with a ModuleInstance object
Evidence: none

- [x] 2.1 Add tests in `internal/cmd/instance/diff_test.go` for scenarios "Controller-owned instance shows no managed-by change", "Instance owned by the cli renders as the cli", "Instance with no ModuleInstance renders as the cli" and "Forbidden read of the ModuleInstance". Verify with `task test:run TEST=<names>`.
- [x] 2.2 In `internal/cmd/instance/diff.go`, add the runtime-name function: it reads the record with `inventory.GetRecord`, returns `opmlabels.ManagedByController` when `inventory.ResolveOwnership` gives `ModeControllerOwned`, else `opmlabels.ManagedByCLI`, and on a read error other than NotFound warns that the owner could not be read and that the managed-by label may be wrong, and returns `opmlabels.ManagedByCLI`. Pass it as `RuntimeName` of the render in `runInstanceDiff`. Verify with the tests of 2.1.
- [x] 2.3 Add one sentence to the `Long` help of `opm instance diff`: on a controller-owned instance the diff renders as the controller. Run `task docs:bundle:check`; it passes.
- [x] 2.4 Run `task check:commit` and `task test`; both pass.
- [ ] 2.5 Add an e2e test in tests/e2e/ for scenario "Controller-owned instance shows no managed-by change": on kind-opm-dev, a ModuleInstance with no spec.owner whose live objects the controller applied with app.kubernetes.io/managed-by: opm-controller; opm instance diff on the same instance file prints "No differences found" and exits 0. Verify with `env -u OPM_CONFIG go test ./tests/e2e/... -run '^TestE2E_Diff_ControllerOwnedShowsNoManagedByChange$' -count=1 -timeout 25m`.
