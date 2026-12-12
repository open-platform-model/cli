# Build report

Base: main

The local `main` was one commit behind `origin/main` during the build, so every range and every base
check used `origin/main` (`bc8f1595`). The branch was fresh against it at the start and at the end.

## Slices

| Slice | Tests commit | Code commit |
| --- | --- | --- |
| S1: The scan task, its config and its tests | `c066cc5e` test(workflows): cover the workflow scan, its config and its install | `04b48f85` ci(workflows): add the pinned workflow scan task and its config |
| S2: No checkout stores its credential | `8ef98ca7` test(workflows): cover the repository scan for stored credentials | `a5545a9f` ci(workflows): store no credential in any checkout |
| S3: The registry logins and the release App token | `3b53bd82` test(workflows): cover the registry logins and the release token scope | `ba0ce94f` ci(release): pass the login values by env and scope the app token |
| S4: The title check trigger and the cooldown on Go modules | `ed26981a` test(workflows): cover the title check trigger and the gomod cooldown | `e82d4162` ci(workflows): run the title check on pull_request and cool down gomod |
| S5: The OpenSpec lockfile, and the scan of the repository in both Lint jobs | `b77a6bf8` test(workflows): cover the openspec lockfile and the repository scan | `7b992a66` ci(workflows): scan the repository and lock the openspec install |

Docs commit: `aaf39662` docs(workflows): describe the workflow scan and the openspec lockfile.

No test correction commit and no fix slice was made.

## What the checks printed

- The scanner tests (`task workflows:scan:test`): 15 of 15 cases after S1, 16 after S2, 20 after S3,
  24 after S4, 32 of 32 after S5 and after the docs commit.
- `task cascade:wiring:check`: `cascade wiring: ok` after every slice. It ran offline, so the copy was
  not compared with the org repository.
- `task workflows:scan` on the repository after S5: `No findings to report (1 ignored, 20 suppressed)`.
  The one ignored finding is the trigger of `cascade-gates.yml`. The unchanged tree showed 23
  suppressed findings beside its 30 findings; they are the findings of the stricter levels, which the
  design leaves out. Which three of them went away was not read.
- `task openspec:check` with the OpenSpec CLI installed from the lockfile first on `PATH`: 70 passed,
  0 failed. `.github/openspec/node_modules/.bin/openspec --version` printed `2.1.1`.
- The lockfile: version 3, 66 packages beside the root, each from the npm registry with an integrity
  hash, none with an install script.
- `bash .github/scripts/lint-config-check-test.sh`, which S1 and S5 could affect: 30 of 30 pass after
  S1 and after S5, with the pinned linter first on `PATH`.

## The base failure, and the changed form of the test command

Before the first slice, `task test` failed on the unchanged tree in one integration program,
`tests/integration/apply-staging`:
`FAIL: cleanup: StagingTest/sample in opm-staging-test: kind "StagingTest" of opmodel.dev/v1alpha1 is not served by the cluster`.
The same program failed with the same line on a clean worktree of `origin/main`, so it is a base
failure and not a failure of this change. CI does not run that program. Its home is the issue
open-platform-model/cli#402.

The owner answered on 2026-12-12 in the Plannotator Inbox: run the tests without that one program.
So the build ran the test command in this changed form at every step: `task test:unit`, then each
program of `task test:integration` except `apply-staging` with `go run`, in the order of the
Taskfile, then `task test:e2e`. Every later verify runs it in the same form.

One difference from that form, which verify found: the helper script that the build used for these
runs, at the five slices and after the docs commit, exported `OPM_REGISTRY` to the unit part and to
the e2e part too. `task test` sets that variable only for the integration programs. The value was
the default of the Taskfile itself. Verify ran the exact form on the final head with a script of its
own, and it passed.

Each run of the changed form, and what it showed:

| When | Result | The e2e suite |
| --- | --- | --- |
| Before the first slice (part by part) | every part passes | run, 153 s |
| S1, before the code commit | passes, 13 integration programs | run, 155 s |
| S2, before the code commit | passes, 13 integration programs | not run again: Go served the result of the S1 run from its test cache |
| S3, before the code commit | passes, 13 integration programs | not run again: served from the test cache |
| S4, before the code commit | passes, 13 integration programs | not run again: served from the test cache |
| S5, inside the parts of `task check` | passes, 13 integration programs | run, 186 s |
| After the docs commit | passes, 13 integration programs | run, 169 s |

`task check` holds `task test`, so it cannot pass as one command on this machine. For the gate of S5
its parts ran one by one in the order of the Taskfile, with the test part in the changed form: `fmt`
(it rewrote no file), `vet`, `lint`, `cite-lint`, `openspec:check`, `docs:bundle:check`, the tests,
`cascade:wiring:check`, `workflows:scan:test` and `workflows:scan`. Every part passed. `task check`
as one command was never run.

## Who ran which gate

The writers ran the scanner tests, the wiring check, `task lint`, `task check:commit` and
`task test:unit`. The session ran the integration programs and the e2e suite itself, one run at a
time, because they use the shared cluster `kind-opm-dev`. That is a choice of the session, not of
the plan.

## Machine setup of every check

The pinned golangci-lint 2.11.4 and zizmor 1.33.1 stood first on `PATH`, from a scratch folder
outside the repo. The zizmor archive has the sha256 that `Taskfile.yml` pins, and the golangci-lint
archive matches the checksum file of its release. `GOTOOLCHAIN=go1.26.10` was set, and `OPM_CONFIG`
was not exported. With the machine's own golangci-lint 2.11.3, two cases of
`lint-config-check-test.sh` fail on the unchanged tree too, `pass` and `invalid-config`; with the
pinned version all 30 pass.

## Guard tests

- `no-ignore-comment` guards the scenario "No workflow carries an ignore comment". No workflow held
  such a comment before the change. The session broke it for one run (an ignore comment added to
  `labels.yml`): the case failed with `a workflow carries an ignore comment`. The file was restored
  with `git checkout`, and the case passed again.
- The Done when part "`task cascade:wiring:check` passes" of S1 has no new test: the existing check
  is the gate, and it passed before and after the slice.

## Red checks

Every new case of every slice was red before its code, on the assertion of its own scenario, except
the guard above. No red check failed and no test writer ran twice.

- S1 has no stub. Before the code, the tasks `workflows:scan` and `workflows:scan:install` did not
  exist, so 12 of its 14 red cases failed because the task call failed. Each case still failed on its
  own assertion (an audit name missing in the output, a pass that did not come, a message that did
  not name the install task), and two cases also check their own set-up, so that a missing task
  cannot make them pass. The session took that as red for the right reason.
- The test writer of S4 applied the expected fix to `pr-title.yml` and `dependabot.yml` in the
  worktree for one trial run, and restored both files. Its brief did not ask for that. The session
  checked before the tests commit that the tree held only the test script, and the four cases were
  red.

## Test lock

The test script `.tasks/workflows-scan-test.sh` matches no test-file pattern of the repo, as the
design says. The session compared the script and the fixture trees with the newest tests commit of
each slice by hand, and ran the lock with the repo's patterns too. No file differed in any slice.
The test lock at verify reads only the patterns, so it does not see an edit of the script.

## Checks that failed

None after the first slice started. The one failure of the build is the base failure above.

## Disputed tests

None.

## Bugs

- Bugs fixed: none.
- Bugs left: none reported by a writer.
- Lead: `tests/integration/apply-staging` fails on a cluster that holds none of its test objects.
  Read from the code and not proven: its cleanup waits for a custom resource whose kind the cluster
  does not serve, and the lookup now ends with an error where the program expects "absent". Home:
  open-platform-model/cli#402.

## Stops

1. The first build session stopped on 2026-12-12 before the first slice, when the account of the
   session changed. It had written the plan gate record, pushed the branch and opened the draft pull
   request. It left no commit of a slice and no file in the tree. This run resumed at Before the
   first slice and started S1 at its first step. This report does not hold the assumptions, bugs and
   failed checks of that earlier run; git holds no slice commit of it.
2. This run stopped before the first writer on the base failure above, and waited for the owner.
   Answer: run the tests without that one program. The build then went on from S1.

## Not proven by a test

As the design says, no test of the repo can start a workflow. Nothing of the build is pushed, so no
run on GitHub has shown any of this yet: the scan steps in both `Lint` jobs, the title check on the
`pull_request` trigger, release-please with the limited App token, and GoReleaser, the template
publish and the fixture publish with no stored credential and with the login values in `env:`. No
writer found a step or a script that needs the stored credential; GoReleaser was read, not run.

## Assumptions of the writers

Each line gives the question, then the choice.

S1, tests:

- What proves that the output names the workflow file? It holds the path of the file inside the
  fixture tree, such as `tag-pin/.github/workflows/tag-pin.yml`.
- How is the tree given to the scan? As `DIR`, a path relative to the repo root.
- What does "and nothing else" cover in the config? The whole document, compared as JSON, so no
  other top-level key is allowed.
- Which ignore comments count? `zizmor:` followed by `ignore`, with any space between them.
- How is a matching archive set up? The test passes the sha256 of its own archive as `ZIZMOR_SHA256`
  on the command line of the task.
- How is a wrong archive set up? The same archive against the real pin.
- What proves that the folder holds the scanner? `zizmor` there is executable and prints the marker
  of the archived file.
- What proves "fails before it scans"? A stand-in scanner of another version logs every call other
  than the version call, and the log must be empty.
- What counts as a step that runs a task? Its `run:` text holds `task <name>` as a whole word. The
  order of the steps is tested, and not that one follows the other directly.
- Not tested, because no scenario of S1 asks for it: that each exception has its reason in a comment.

S1, code:

- Where does the step "Workflow scanner tests" go? Directly after the install step.
- Where does the scan step of `pr.yml` go? To S5, which owns it.

S2, tests:

- Must the whole scan pass in S2? No: the case checks only that the output names no `artipacked`.
- What if the scanner never ran? A failed scan that names no audit fails the case as "did not run".
- Does each case scan the repository again? No: one scan serves every case that reads it.

S2, code:

- Where does the new key go in a checkout? Last in its `with:` block, and a checkout with no `with:`
  gets one directly after `uses:`. The writer made the 17 edits with a throwaway script outside the
  repo; the diff holds 17 new keys and 13 new `with:` lines, and removes nothing.

S3, tests:

- Which text is script text? Only the `run:` text of a step. A value under `env:` or `with:` is not.
- What counts as an expression of `secrets` or of the actor name? Any expression that holds
  `secrets` as a whole word, or `github.actor` in dot or bracket form, in any letter case.
  `github.actor_id` and `github.triggering_actor` do not count.
- How is the token step found? The one step of the `release-please` job that uses the App token
  action. `owner` and `repositories` are compared as the exact strings of the spec.
- Does the Done when line need tests of its own? Yes: two cases read the scan of the repository for
  `template-injection` and `github-app`.

S3, code:

- Where does the comment on the token go? Above the step, at the end of the comment that stood there.
- Do the login steps get a comment? No: no old comment described the old form.

S4, tests:

- Is the order of the trigger types fixed? No: they are compared as a set.
- What is "its only grant"? Over the top level and every job, the entries that are not `none` are
  exactly `pull-requests: read`. A missing block or a string such as `read-all` fails.
- What is a checkout step? A step that uses the checkout action. A `git` call in a `run:` step is not
  checked.
- How many `gomod` entries? Exactly one, with `default-days` as the number 7.
- Not tested, because no scenario asks for it: that the weekly schedule and the ignore rules of the
  entry stay.

S4, code:

- Which words for the comment of the job? "pull_request with no checkout: the action only reads the
  title, with a read-only token."
- Which words for the cooldown comment? Those of the entry for actions, with "Go module".

S5, tests:

- What is "its only dependency"? `dependencies` holds the one key, and the other dependency lists are
  absent or empty.
- What is an exact version? A full version number with no range sign. The case does not fix it to
  2.1.1, so a later bump stays green.
- What counts as `npm install`? Also its short forms `i`, `in` and `add`.
- What is "no version number" in the install task? No dotted number, and no number after the package
  name.
- What counts as "runs the tasks" in `check`? A `task:` entry, a `task <name>` command or a `deps`
  entry. The order is not checked.
- Does the case of the push `Lint` job check the Task step? No: the scenario asks for install, then
  scan.
- How is "openspec:check with the CLI from the lockfile" tested? At the files: each `openspec` job
  puts the folder of the lockfile install on the path after its `npm ci` step, then runs the check.
  The real install needs the network, so it is a gate of the build and not a case.
- Not tested: that `task check` passes as a run (the script cannot call a task that calls the
  script), and that the description of `check` names the new tasks.

S5, code:

- Which name does the package file carry? `opm-cli-openspec`, private.
- Does the Task step of `ci.yml` get a name? No, as in the other jobs.

Docs:

- Does the new row of `CONTEXT.md` follow the rule on pointers? It has the form of the rows around
  it, which name a file under `references/` and then folders.
- The row of `task check` in `AGENTS.md` now also names `cascade:wiring:check`, which the task ran
  before this change and the row did not name.
- No doc named the trigger of the title check, so none changed for it.

## Choices of the session

- The commit scopes `workflows` and `release`: the repo guide lists no scope for CI work.
- The title of the pull request is not checked or changed by the build.

## Text fixes after the last verify pass

Verify passed on the commit `ebf941a5` with no finding. One commit follows it, and it changes only
this report: it adds the difference of the helper script that verify found (The base failure, and
the changed form of the test command, above) and this section. It changes no code, no test, no
workflow and no doc of the repo. No verify pass read this commit, because it is a correction of the
build's own record made after the pass. `task check:commit` ran before the commit. The result review
shows it.

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules

Check command: task check:commit, exit 0 at each of the five code commits and at the docs commit; not run, tests commit, at each of the five tests commits

### Answers

- Answer: base | bc8f1595a50efcdd9d1f5b14a6901d04ec854a0e | changed | tests/integration/apply-staging, kind StagingTest of opmodel.dev/v1alpha1 is not served by the cluster, run as task test:unit, then each program of task test:integration except apply-staging with go run, then task test:e2e | 2026-12-12T17:21Z
