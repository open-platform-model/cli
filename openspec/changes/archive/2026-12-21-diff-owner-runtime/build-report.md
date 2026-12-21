# Build report: diff-owner-runtime

Base: main

## Slices

- S1, the instance-file render takes a runtime-name chooser:
  - 675df54d test(render): cover the runtime-name chooser of the instance-file render
  - 3689c0fb refactor(render): let the instance-file render take a runtime-name chooser
- S2, `opm instance diff` renders a controller-owned instance as the controller:
  - be7a03f5 test(instance): cover the owner-aware runtime name of instance diff
  - 4d47d8f2 test(instance): name the results of the diff test helpers (test correction)
  - 3bc28dc0 fix(instance): render a controller-owned instance as the controller in diff

## Assumptions

- S1 tests: which fixture renders more than one object? The render package's skip-unprovided fixture with `backup: false` (3 objects).
- S1 tests: what is a general error? `*opmexit.ExitError` with `ExitGeneralError`, the class that `FromInstanceFile` uses for its option checks.
- S1 tests: how often is the chooser called? Once per render.
- S1 tests: expected values are the literals `opm-controller` and `opm-cli` from the spec, so a drift of a constant is also caught.
- S1 code: what does the chooser get when the instance has no metadata? Empty name and namespace.
- S1 code: what does an empty chooser result do? It keeps the package `RuntimeName` (`opm-cli`).
- S2 tests: the runtime-name function is an unexported `diffRuntimeName(*kubernetes.Client)` that returns the chooser.
- S2 tests: the warning is checked by substrings (WARN, ModuleInstance, the instance name, the cause, `managed-by`, `may be wrong`).
- S2 tests: a NotFound read gives no warning; owners `""` and `controller` count as controller-owned.
- S2 tests: the end-to-end tests compose the chooser, `render.FromInstanceFile` on an offline fixture and `executeInstanceDiff`. They do not reach the wiring line in `runInstanceDiff`, which builds a real cluster client; the session read that line.
- S2 code: the warning names the ModuleInstance as `ModuleInstance/<name>` with its namespace and the error.
- Docs: the README command table is the only doc that says what `instance diff` compares.

## Bugs, fix slices and leads

None.

## Disputed tests

- S2, round 1: the code writer disputed `internal/cmd/instance/diff_test.go`. The check command failed on two gocritic `unnamedResult` findings in its helpers `chooseRuntimeName` and `renderDiffFixture`. Ruling by the repo lint standard (`.golangci.yml`; the spec is silent on test helpers): the code writer is right. A fresh test writer named the results; no assertion changed. Correction commit: 4d47d8f2. The set-aside code came back unchanged and passed.

## Guard tests

- `TestFromInstanceFile_NilRuntimeNameKeepsCLIIdentity` guards the scenario "Runtime identity stays in sync with Go constant".

## Base failures and changed forms

- `task check:commit` fails on this machine: the installed golangci-lint is 2.15.0 and the repo pins v2.11.4. Owner answer: Run it changed. Every check ran as `GOTOOLCHAIN=go1.26.10` with the scratch golangci-lint v2.11.4 first on PATH, and passed 70 of 70.
- `tests/integration/apply-staging` fails on `main` too (open-platform-model/cli#402). Owner answer: Keep it out. `task test` stops at that program, so after each run the session ran the 12 later integration programs one by one and e2e (`env -u OPM_CONFIG go test ./tests/e2e/... -timeout 25m`, test cache cleaned). All passed at each run.
- `module-apply` and `skip-unprovided` failed at Set-up with `list.Concat: non-concrete value _`. They passed on every later run, so they are no base failure.

## Failed checks

- S2, round 1, check command: the two lint findings above. Restored by the test correction 4d47d8f2; the check then passed.

## Stops

- The build stopped at Set-up for the two owner questions above, and resumed after the answers.

## Commits of the build

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules

Check command: `task check:commit`, run as `GOTOOLCHAIN=go1.26.10` with golangci-lint v2.11.4 first on PATH, passed at each code commit and at the docs commit.

## Docs

- 6b2e4d66 docs(readme): say that instance diff renders a controller-owned instance as the controller

## Numbers

| Slice | Scenarios | Tests | Seconds of its test list |
| --- | --- | --- | --- |
| S1 | 3 | 4 | 19.3 |
| S2 | 4 | 8 | 9.5 |

| Stage | Seconds of the whole suite |
| --- | --- |
| Set-up | 37.3 |
| Whole suite and docs | 33.4 |
| Whole suite and docs | 47.1 |

The seconds count the runner's `task test` only, which stops at `apply-staging`; the later integration programs and e2e ran outside the runner.

### Answers

- Answer: base | 2124af6325a75758906f0133f111462fe9b81a43 | changed | task check:commit, lint-config: installed golangci-lint 2.15.0 but the repo pins v2.11.4 run as GOTOOLCHAIN=go1.26.10 PATH=<folder of golangci-lint v2.11.4>:$PATH task check:commit | 2026-12-20T19:31Z
- Answer: base | 2124af6325a75758906f0133f111462fe9b81a43 | keep | tests/integration/apply-staging, cleanup: kind StagingTest of opmodel.dev/v1alpha1 is not served by the cluster | 2026-12-20T19:31Z

## Fix round

Round 1, after verify pass 1.

| Finding | Route | Outcome | Commit |
| --- | --- | --- | --- |
| F7, an empty chosen runtime name fell back to opm-cli | owner, then test-first | fixed | a0782322, 99216b74 |
| F8, import order in `internal/cmd/instance/diff.go` | fix | fixed | 99216b74 |
| F9, the unread-owner warning did not say how to fix it | fix | fixed | 99216b74 |
| F10, no integration test task for the ModuleInstance read | test-first | fixed | 538a500d, 99216b74 (task 2.5 ticked) |
| F11, two render-as-cli tests not table-driven | test-first | fixed | 538a500d |
| F12, the kernel-render spec said every render uses opm-cli | owner, then test-first | fixed | a0782322 |
| F14, the same kernel-render contradiction | owner, then test-first | fixed | a0782322 |

Questions to the owner and answers:

- An empty chosen runtime name: refuse it as a general error.
- The kernel-render spec: add a MODIFIED delta with the instance diff exception.
- The diff right after a handover from the cli to the controller: keep the diff as it is, and open an opm-controller issue. It is open-platform-model/opm-controller#396.

Leads: D1 to D7 of pass 1 stay leads. The fix of F7 settles D3, and the fix of the env.go comment settles D7. Outside the change: `opm instance diff` exits 0 when it finds differences.

Commits: 538a500d (tests), a0782322 (tests and the kernel-render delta), 99216b74 (fix).

Whole suite: `task test` passed up to the kept base failure `apply-staging`; the 12 later integration programs and e2e passed.

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules
Check command: `task check:commit`, run as `GOTOOLCHAIN=go1.26.10` with golangci-lint v2.11.4 first on PATH, passed (70 of 70) at 99216b74.

## Fix round

Round 2, after verify pass 2.

| Finding | Route | Outcome | Commit |
| --- | --- | --- | --- |
| F20, the `Scenario:` lines of `TestInstanceDiff_RendersAsCLI` stood on the table rows, not before its first statement | test-first | fixed | 68633a67 |

The fix is comment lines in one test file, so the test is a guard and no code writer ran. No question went to the owner.

Leads: F16 (D8), F17 (D9) and F18 (D10) of pass 2 stay leads.

Commits: 68633a67 (tests).

Whole suite: `task test` passed up to the kept base failure `apply-staging`; the 12 later integration programs and e2e passed.
