## 1. Stop the controller before the finalizers are removed

Seam: `controller.Uninstall` against the fake cluster; the cobra command `controller uninstall`.
Evidence: none.

- [x] 1.1 Add tests for the scenarios of "Uninstall stops the controller before it removes finalizers" and "Partial finalizer-removal failure blocks the delete step"
- [x] 1.2 Delete and wait for the controller in `internal/controller` before the finalizers are removed
- [x] 1.3 Add the `--timeout` flag and the help text in `internal/cmd/controller`, and update `README.md` and the e2e test comments
- [x] 1.4 Run `task lint`, `task test` and `task openspec:check`
