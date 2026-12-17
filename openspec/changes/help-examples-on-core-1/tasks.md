# Tasks

## 1. The version examples name a release on core 1

Seam: the help text of each command, read from its constructor in a Go test of its package; the parser of the `--version` value, in its table test
Evidence: `evidence/01-example-run/README.md` (outside tool: the released cli 1.0.0-beta.18 refuses the build of `web_app` 1.0.4, builds 1.1.0, and vets the instance package of 1.1.0 only)

- [ ] 1.1 `internal/modref/modref_test.go`: in the table test of `ParseSelector`, add `v1.1.0` to the refused values, and assert that each refusal holds the words `v1 or 1.1.0`. It covers the scenario "Malformed selector". Verify: the test fails on the old words.
- [ ] 1.2 `internal/cmd/module/build_test.go` and `internal/cmd/module/apply_test.go`: one test in each, on the help text that the constructor of the command returns. The test of `module build` covers the scenario "module build shows a pinned release on core 1": the text on `--version`, the example of a pinned release, and no `1.0.4`. The test of `module apply` covers "module apply shows a pinned release on core 1". Verify: both fail on the old help.
- [ ] 1.3 `internal/cmd/instance/init_test.go`: one test on the help text that the constructor returns. It covers the scenario "instance init shows a pinned release on core 1". Verify: it fails on the old help.
- [ ] 1.4 `internal/modref/modref.go`: the refusal of a malformed `--version` value ends with `e.g. v1 or 1.1.0`. Verify: the test of 1.1 passes.
- [ ] 1.5 `internal/cmd/module/build.go` (the text on `--version` and the example of a pinned release) and `internal/cmd/module/apply.go` (the text on `--version`): `1.1.0` in place of `1.0.4`. Verify: the tests of 1.2 pass.
- [ ] 1.6 `internal/cmd/instance/init.go` (the example of a pinned release): `1.1.0` in place of `1.0.4`. Verify: the test of 1.3 passes.
- [ ] 1.7 The command reference: `task docs:bundle` builds, and the built page of `opm module build` holds `--version 1.1.0` and no `1.0.4`. `task docs:bundle:check` passes.
- [ ] 1.8 Gates: `task lint`, `task check:commit` and `task test` pass.
