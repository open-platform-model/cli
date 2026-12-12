# Design

## Context

See `proposal.md` for the motivation. The state of `main` that shapes the design:

- The first real scanner run on the workflows reports 30 findings (`evidence/01-scanner-run/README.md`): 17 checkouts that store their credential, 3 registry logins with the actor name in script text, 1 App token step with no permission named, 2 workflows on `pull_request_target`, 4 calls of the docs-kit `publish.yml` by tag, no cooldown on the `gomod` entry of `dependabot.yml`, and 2 installs of the OpenSpec CLI outside a lockfile.
- `main` requires two checks, `Lint` and `E2E (kind, embedded operator)`. Two jobs carry the name `Lint`: the `lint` job of `pr.yml`, which runs on a pull request into `main` and has Task, and the `lint` job of `ci.yml`, which runs on every push and has no Task.
- The `lint` job of `pr.yml` already holds the offline config gates as steps: the wiring check, the cascade task tests and the docs-kit pin check. The wiring check allows only pinned actions before its own step.
- No job of the cli pushes with git. The only git commands that reach a remote after a checkout read a public repository.
- No spec of the cli states a rule on a stored credential, on a value in script text, on the scope of the App token, on a cooldown or on a scanner. No spec states a general rule on how a CI step installs a tool binary; the one case, kind in the integration job, is an exact version with a verified checksum.
- No Go test reads a workflow file. The repo tests its scripts with shell tests.
- `.github/`, `.tasks/` and the Taskfiles need a code owner review.

## Goals / Non-Goals

**Goals:**

- The scan of the repository reports no finding, and a required check fails when one comes back.
- Every exception is written once, with its reason, in a file that the scanner reads.
- The same task runs the scan in CI and on a developer machine.
- The task names, the config layout and the CI steps are those of the library repo, which went first in the hardening pass.

**Non-Goals:**

- The stricter levels of the scanner. They add 23 findings of low severity on permission comments, concurrency groups and names.
- The audits that need the GitHub API.
- The Task version `3.x` in five workflow steps. The scanner does not report it. The `lint` job of `ci.yml` gains a sixth such step.
- A change of `cascade-gates.yml`, of `docs.yml` or of any docs-kit pin.
- A Dependabot entry for the OpenSpec lockfile. The OpenSpec version moves by hand, in every repo of the workspace together.
- The requirement of `pr-workflow` that counts six jobs where the workflow has seven.

## Research & Decisions

The decisions stand in `decisions.md`. This section holds what the research found.

### The scanner on today's tree

**Context**: The list of findings came from reading the workflows. Nobody had run the scanner.
**Explored**: zizmor 1.33.1, offline, at its three levels of strictness: `evidence/01-scanner-run/README.md`.
**Finding**: 30 findings at the default level. Three were not on the list: the trigger of `cascade-gates.yml`, and the two installs of the OpenSpec CLI. The scanner reports the App token step, which the list held as a hand finding. It does not report a floating tool version.

### The proposed edits on a copy of the tree

**Context**: The design rests on how the scanner reads its config, what each fix does to the scan, and what the other gates of the repo say to the new steps.
**Explored**: The config, every fix, the three tasks and the CI steps on a throwaway copy, and fifteen small trees: `evidence/02-fixed-tree/README.md`.
**Finding**: With the config and the fixes the scan reports nothing. The wiring check, the docs-kit pin check and the lint config check pass with the new steps. A scan of the repository root does not read a workflow in a nested `testdata` folder, and a scan of such a folder uses the config of the repository root, so fixture trees inside the repo work.

Two things the scanner does not see at its default level, so a test that reads the files holds them:

- A secret alone in script text. The scanner refuses the actor name there, and the three login lines hold both.
- The repository of an App token. The scanner is content with one `permission-*` input.

### A job with no stored credential

**Context**: Seventeen checkouts stop storing the token of their job. A later step that used the stored token would fail.
**Explored**: Every workflow step and every script that a workflow runs, for a git command that reaches a remote; the GoReleaser docs and source; one anonymous fetch: `evidence/05-outside-facts/README.md`.
**Finding**: No step pushes, clones or pulls. The `lint` job of `pr.yml` fetches one commit by its SHA, which works with no credential on this public repository, and the step only warns when it fails. The release pin check reads public repositories by their full address. GoReleaser takes its token from the `GITHUB_TOKEN` variable of its step and reads only the local clone with git. `task -x deps:cascade:test` works in sandboxes of its own. GoReleaser was read, not run.

### The scope of the release App token

**Context**: The token step names no repository and no permission, so the token can do what the installation of the App can do.
**Explored**: What the release-please job does with the token, and the same step in library: `evidence/05-outside-facts/README.md`.
**Finding**: Only the release-please action gets the token. It pushes the release branch, makes the tag and the draft release, and opens and labels the release pull request. Library has cut its releases since 2026-10-04 with a token for its own repository with `contents: write` and `pull-requests: write`. The cli differs in one point: release-please makes the tag itself and a draft release, both through the contents permission. No run of the cli has used the narrower token.

### The title check on the pull_request trigger

**Context**: The README of the title check action says that a pull request from a fork fails under `pull_request`.
**Explored**: The source of the action at its pinned commit and the GitHub docs: `evidence/05-outside-facts/README.md`.
**Finding**: The action makes one read call with the workflow token. The GitHub docs say that a workflow from a fork gets a read-only token under `pull_request`. The two sources differ, and the GitHub docs are the primary one. None of the last 300 pull requests of this repo came from a fork. The title check is not a required check.

### The OpenSpec CLI from a lockfile

**Context**: The scanner reports `npm install -g` of the OpenSpec CLI in two jobs. The version is exact, and the 65 packages that come with it are not.
**Explored**: A `package.json` with the one dependency, its lockfile and `npm ci` in a scratch folder; the library check of the package: `evidence/02-fixed-tree/README.md`, `evidence/04-library-check-openspec/`.
**Finding**: `npm ci --ignore-scripts --prefix <folder>` installs the same version from the lockfile, the binary stands in `<folder>/node_modules/.bin/`, and the scanner does not report the command. The lockfile holds 67 packages, none with an install script. The library check has one flag, one maintainer on npm, which is true and not new: the repo depends on this package today.

### The scanner as a new tool

**Context**: The scanner is new to the repo.
**Explored**: The library check and a read of the project: `evidence/03-library-check-zizmor/`.
**Finding**: No flag. MIT licence, releases since 2024-10-27, no vulnerability known to OSV. One advisory of the project concerns debug logging of a token, and this change gives the scanner no token.

## Decisions

The decisions of this change stand in `decisions.md`.

## The form in files

The Taskfile holds the pin and three tasks:

```yaml
vars:
  ZIZMOR_VERSION: 1.33.1
  # sha256 of zizmor-x86_64-unknown-linux-gnu.tar.gz of that release
  ZIZMOR_SHA256: 3e6a301c7a820a2501915f5a9de8c0486da82bdec7965f068477538a98743d43

tasks:
  workflows:scan:install:
    desc: Install zizmor at ZIZMOR_VERSION into DIR (linux amd64), checked against ZIZMOR_SHA256 before anything from it runs
    requires:
      vars: [DIR]
    cmds:
      - |
        set -eu
        name=zizmor-x86_64-unknown-linux-gnu.tar.gz
        mkdir -p "{{.DIR}}"
        curl -sSfL --proto '=https' --tlsv1.2 -o "{{.DIR}}/$name" \
          "https://github.com/zizmorcore/zizmor/releases/download/v{{.ZIZMOR_VERSION}}/$name"
        echo "{{.ZIZMOR_SHA256}}  {{.DIR}}/$name" | sha256sum -c -
        tar -xzf "{{.DIR}}/$name" -C "{{.DIR}}" zizmor

  workflows:scan:
    desc: Scan the workflows and the Dependabot config with zizmor at ZIZMOR_VERSION, offline (DIR=<tree> scans another tree under .github/zizmor.yml)
    vars:
      DIR: '{{.DIR | default "."}}'
    preconditions:
      - sh: test "$(zizmor --version)" = "zizmor {{.ZIZMOR_VERSION}}"
        msg: "zizmor is not {{.ZIZMOR_VERSION}} on PATH: run `task workflows:scan:install DIR=<a folder on PATH>` (linux amd64), or install that version"
    cmds:
      - zizmor --offline --no-progress "{{.DIR}}"

  workflows:scan:test:
    desc: Test .github/zizmor.yml, the scan and install tasks and the workflow files (offline)
    cmds:
      - bash .tasks/workflows-scan-test.sh
```

The scanner config, `.github/zizmor.yml`:

```yaml
rules:
  unpinned-uses:
    config:
      policies:
        # docs-kit's publish.yml is pinned by docs-kit release tag, never a
        # SHA: the signing certificate of a docs bundle names the workflow at
        # that ref, and the site trusts only docs-kit's v* tags. The org
        # ruleset tags-immutable refuses a moved or re-created tag. Every
        # other action keeps the default, a full commit SHA.
        "open-platform-model/docs-kit/*": ref-pin
  dangerous-triggers:
    ignore:
      # cascade-gates.yml runs on pull_request_target by the
      # release-cascade-wiring spec: it checks out no code, and the wiring
      # check holds its triggers, grants and jobs to one fixed shape.
      - cascade-gates.yml
```

The steps of the `lint` job of `.github/workflows/pr.yml`, after "Verify the docs-kit pins agree":

```yaml
      - name: Install the pinned workflow scanner
        run: |
          task workflows:scan:install DIR="$RUNNER_TEMP/zizmor"
          echo "$RUNNER_TEMP/zizmor" >> "$GITHUB_PATH"

      - name: Workflow scanner tests
        run: task workflows:scan:test

      - name: Scan the workflows
        run: task workflows:scan
```

The steps of the `lint` job of `.github/workflows/ci.yml`, after "Verify the docs-kit pins agree". The job has no Task today, so it gets the Task step in the form of the other five:

```yaml
      - uses: go-task/setup-task@a00fbb05ce67b35648be3c78cbc9fd85354c757e # v2.2.0
        with:
          version: 3.x

      - name: Install the pinned workflow scanner
        run: |
          task workflows:scan:install DIR="$RUNNER_TEMP/zizmor"
          echo "$RUNNER_TEMP/zizmor" >> "$GITHUB_PATH"

      - name: Scan the workflows
        run: task workflows:scan
```

Each of the three registry logins, in `release.yml` (two) and `publish-fixtures.yml` (one):

```yaml
        env:
          GHCR_TOKEN: ${{ secrets.GITHUB_TOKEN }}
          GHCR_USER: ${{ github.actor }}
        run: echo "${GHCR_TOKEN}" | docker login ghcr.io -u "${GHCR_USER}" --password-stdin
```

The token step of the `release-please` job gains four inputs. The key is still read only as the `private-key` input:

```yaml
          owner: ${{ github.repository_owner }}
          repositories: ${{ github.event.repository.name }}
          permission-contents: write
          permission-pull-requests: write
```

The OpenSpec CLI. `.github/openspec/package.json` is private and holds one dependency, `"@fission-ai/openspec": "2.1.1"`. Its `package-lock.json` is written by `npm install --package-lock-only --ignore-scripts` in that folder. `.gitignore` gains `/.github/openspec/node_modules/`. The install step of the two `openspec` jobs:

```yaml
      - name: Install openspec
        run: |
          npm ci --ignore-scripts --prefix .github/openspec
          echo "$GITHUB_WORKSPACE/.github/openspec/node_modules/.bin" >> "$GITHUB_PATH"
```

The developer task keeps its global install and reads the version:

```yaml
  openspec:install:
    desc: Install the openspec CLI at the version that .github/openspec/package.json names
    cmds:
      - npm install -g --ignore-scripts "@fission-ai/openspec@$(node -p "require('./.github/openspec/package.json').dependencies['@fission-ai/openspec']")"
```

The tests are one shell script, `.tasks/workflows-scan-test.sh`, in the form of the other script tests of the repo. Its fixture trees stand under `.tasks/workflows-scan/testdata/`, one folder for each case, each with its own `.github/` folder. The script calls the tasks, and reads the workflow and config files with the `yq` and the `jq` of the runner, as the wiring check does. For the install it puts a stand-in for `curl` on `PATH`.

The other edits: `persist-credentials: false` on seventeen checkouts, the `on:` block and the two comments on the trigger in `pr-title.yml`, two lines in the `gomod` entry of `dependabot.yml`, and two lines in the `check` task.

No Go file changes, and no `opm` command changes.

## Risks / Trade-offs

- [The narrower App token lacks a permission that release-please needs in the cli] → The first push to `main` after the merge runs release-please, long before a release. A refused call fails that job in the open, and the remedy is one more `permission-*` line. Library runs the same scope.
- [A publishing job needed the stored credential after all] → The next beta release shows it, before 1.0.0. The read found no git command that pushes, and GoReleaser gets its token from its step.
- [A pull request from a fork fails the title check on the new trigger] → The check is not required, so such a pull request can still merge, and the GitHub docs say the read call works. The first pull request from a fork shows it.
- [GitHub takes the other `Lint` job for the required check] → Both jobs run the scan, so neither can pass with a finding. Which one GitHub takes was not read.
- [The download of the scanner fails and stops a `Lint` job] → The step fails with the download error as its last lines. A rerun of the job is the remedy. The steps stand after the offline gates and before the linter.
- [A bump of the scanner reports new findings on an unchanged tree] → The pin moves only by a hand-made pull request, which then carries the fixes or the new exceptions with a spec delta.
- [The pin policy accepts any ref of docs-kit, a branch included] → `task docs:pins:check` holds every docs-kit ref to the release tag of `.opm-docs-version`, in the same job.
- [The ignore for `cascade-gates.yml` goes by file name] → The wiring check holds the triggers of that file to one fixed value.
- [The OpenSpec version of the cli now lives in a lockfile, and in the other repos it does not] → A bump of OpenSpec in the cli is an edit of the package file and a new lockfile, and the docs say so. Library keeps the unlocked install inside a task, where the scanner does not look; that is a matter for the hardening pass, not for this change.
- [A package of the lockfile gets a known vulnerability and nothing proposes the fix] → The lockfile makes the 67 packages visible to the dependency graph of GitHub, which they are not today. A fix is a new lockfile by hand.
- [`task check` fails on a machine with no scanner at the pinned version] → The message of the task names the install task. The install task covers linux amd64; on another system the developer installs that version.
- [The test lock of the build covers the fixture trees, which match the test file patterns of the repo, and not the test script] → The script is short, and a review of the pull request reads it.
- [An offline scan does not see an action with a known vulnerability] → Dependabot alerts watch for those. The scan stays the same on the same tree.
- [The Dependabot pull request for `setup-go` conflicts in git with the new `with:` blocks] → Whichever lands second is brought up to date. Dependabot does that for its own pull request.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| The workflow scan | `task workflows:scan`, on fixture trees and on the repository | A rule that stops refusing, an exception that stops holding, a finding in the repository, a scan with a scanner of another version | The audits that need the GitHub API; the stricter levels of the scanner | The scanner: the real binary at the pinned version, with no network |
| The scanner install | `task workflows:scan:install`, with a stand-in for the download | An archive that differs from the pin and is still extracted; a matching archive that leaves no binary | That the real download works, and that the pinned sha256 is the one of the real release | The GitHub release of the scanner: a stand-in for `curl` that hands over a prepared archive |
| The workflow and config files | The files, read as YAML or JSON: the files under `.github/workflows/`, `.github/dependabot.yml`, `.github/zizmor.yml`, `Taskfile.yml`, `.github/openspec/package.json` and `.github/openspec/package-lock.json` | A removed or moved scan step, another trigger or a dropped type on the title check, a token step with no repository or with a third permission, a secret in script text, a missing cooldown, another exception in the config, an install of the OpenSpec CLI that is not from the lockfile, a `check` task without the scan | That GitHub runs the files as written | None |
| What GitHub runs | Not proven by a test | Nothing | That the scan steps run in both `Lint` jobs, that the title check reads the title on the new trigger, that release-please works with the limited token, and that GoReleaser, the template publish and the fixture publish work with no stored credential and with the login values in `env:`: no test of the repo can start a workflow. The pull request of this change shows the first two in a real run from a branch of the repo, the first push to `main` after the merge shows the third, and the next beta release shows the rest. | GitHub Actions, the release App and GHCR: the real things, seen only in a run |

## Interface sheet

Settled at Program design.

### The workflow scan

- **Names:** `task workflows:scan`, with the optional variable `DIR=<tree>`. `task workflows:scan:test`. The config file `.github/zizmor.yml`. The pin `ZIZMOR_VERSION` in `Taskfile.yml`.
- **What a caller must know:**
  - `DIR` is the tree to scan, by default the repository. The scan reads `.github/workflows/` and `.github/dependabot.yml` of that tree. A tree inside the repository is scanned under the config of the repository.
  - The scan needs the scanner at the pinned version on `PATH`, and no network and no token.
  - Result: the task passes when the scan reports no finding.
  - Error: the task fails when the scan reports a finding. The output holds, for each finding, its audit in square brackets (`[artipacked]`) and the file with its line.
  - Error: the task fails before it scans when the scanner on `PATH` is not the pinned version. The message names `task workflows:scan:install`.
  - `task workflows:scan:test` is the test runner of this change. It prints one line for each case, and it needs the pinned scanner on `PATH` and the `yq` and the `jq` of the runner.
- **What it hides:** the command line of the scanner, its level of strictness, and how it finds its config.

### The scanner install

- **Names:** `task workflows:scan:install DIR=<folder>`. The pin `ZIZMOR_VERSION` and `ZIZMOR_SHA256` in `Taskfile.yml`.
- **What a caller must know:**
  - `DIR` is required. The task needs the network, and it installs the linux amd64 binary.
  - Result: the task passes, and `<folder>/zizmor` is the scanner. The caller puts the folder on `PATH`.
  - Error: the task fails when the sha256 of the downloaded archive differs from the pin. Nothing is extracted.
  - A value of `ZIZMOR_SHA256` on the command line of the task takes the place of the pin for that call. The tests use it.
- **What it hides:** the name of the archive, the address of the release and the order of download, check and extract.

### The workflow and config files

- **Names:**
  - `.github/workflows/pr.yml`, job `lint`: after the step "Verify the docs-kit pins agree", one step that runs `task workflows:scan:install`, then one that runs `task workflows:scan:test`, then one that runs `task workflows:scan`.
  - `.github/workflows/ci.yml`, job `lint`: one step that runs `task workflows:scan:install`, then one that runs `task workflows:scan`.
  - `.github/workflows/pr-title.yml`: `on` holds only `pull_request`, with the types `opened`, `edited`, `reopened`, `synchronize`; the only grant is `pull-requests: read`; no step uses a checkout action.
  - `.github/workflows/release.yml`, job `release-please`: the step that uses `actions/create-github-app-token` holds the inputs `owner`, `repositories`, `permission-contents` and `permission-pull-requests`, with the values that the spec gives.
  - Every file under `.github/workflows/`: no line holds `zizmor: ignore`, and no script text of a `run:` step holds an expression of `secrets` or of `github.actor`.
  - `.github/workflows/ci.yml` and `.github/workflows/pr.yml`, job `openspec`: one step runs `npm ci --ignore-scripts --prefix .github/openspec`.
  - `.github/openspec/package.json`: `dependencies` holds `@fission-ai/openspec` and nothing else. `.github/openspec/package-lock.json` holds the same version at `packages."node_modules/@fission-ai/openspec".version`.
  - `.github/dependabot.yml`: the `gomod` entry holds `cooldown.default-days: 7`.
  - `.github/zizmor.yml`: `rules.unpinned-uses.config.policies` holds `open-platform-model/docs-kit/*: ref-pin`, and `rules.dangerous-triggers.ignore` holds `cascade-gates.yml`.
  - `Taskfile.yml`: the `check` task runs `workflows:scan:test` and `workflows:scan`; the `openspec:install` task names `.github/openspec/package.json`.
- **What a caller must know:** GitHub, Dependabot, npm and the scanner read these keys. A new exception is a new line in `.github/zizmor.yml` together with a delta of the requirement on scanner exceptions. A new version of the OpenSpec CLI is an edit of the package file together with a new lockfile.
- **What it hides:** the names of the steps and the comments in the files.

## Libraries

Settled at Program design.

- cargo `zizmor` 1.33.1, new: `evidence/03-library-check-zizmor/sheet.md`. The change runs the release binary of that version from the GitHub project of the tool, checked against a committed sha256. It builds nothing from the crate.
- npm `@fission-ai/openspec` 2.1.1, known: `evidence/04-library-check-openspec/sheet.md`. The version does not change. The change adds the lockfile that fixes the 65 packages that come with it.

## Docs

Settled at Slices and tests.

### New

- What the workflow scan is, how to install the scanner, what a red scan step in a `Lint` job means, how an exception is added (a line in `.github/zizmor.yml` with its reason and a delta of the spec), and how the scanner is bumped: a new file `references/workflow-scan.md`.
- How the OpenSpec CLI is bumped in this repo (the package file, then `npm install --package-lock-only --ignore-scripts` in `.github/openspec/`): `references/workflow-scan.md`.
- The tasks `workflows:scan`, `workflows:scan:test` and `workflows:scan:install`: the Commands table of `AGENTS.md`.
- Where to go for a red scan step, a new exception or a bump of the scanner or of the OpenSpec CLI: a row of `CONTEXT.md`.

### Changed

- `task check` also runs the scanner tests and the scan. Search for `task check` and `cascade:wiring:check`.
- The `Lint` jobs also scan the workflows. Search for `Lint` job and `lint-config`.
- The title check runs on `pull_request`. Search for `pull_request_target` and `pr-title`.
- The OpenSpec version that CI installs stands in `.github/openspec/package.json`. Search for `openspec:install` and `openspec@`.

### Retired

none

### Removed

none

## Slices

### S1: The scan task, its config and its tests

Delivers: An action pinned by a tag is refused; A dangerous trigger is refused; A checkout that stores its credential is refused; The actor name in script text is refused; An App token with no permission named is refused; A package installed outside a lockfile is refused; A Dependabot entry with no cooldown is refused; The docs-kit workflow at a release tag is accepted; The cascade gates trigger is accepted; The config holds no other exception; No workflow carries an ignore comment; The downloaded archive matches the pin; The downloaded archive does not match the pin; The scanner on PATH is another version; The pull request Lint job installs the scanner and runs the scanner tests
Seam: The workflow scan; The scanner install; The workflow and config files
May affect: `.github/scripts/lint-config-check-test.sh`
Depends on: none
Done when: `task workflows:scan:test` passes with the pinned scanner on `PATH`, and `task cascade:wiring:check` passes.
Evidence: `evidence/02-fixed-tree/README.md` (outside tool: the config, the fixture trees, the tasks and the wiring check on a copy of the tree); `evidence/01-scanner-run/README.md` (outside tool: the findings on today's tree)

### S2: No checkout stores its credential

Delivers: No checkout of the repository stores its credential
Seam: The workflow scan
May affect: none
Depends on: S1
Done when: `task workflows:scan:test` passes, and the scan of the repository names no `artipacked` finding.
Evidence: `evidence/05-outside-facts/README.md` (no job needs the stored credential); `evidence/02-fixed-tree/README.md` (outside tool: the scan after the fixes)

### S3: The registry logins and the release App token

Delivers: No run step of the repository expands a secret or the actor name; The token step names one repository and two permissions
Seam: The workflow scan; The workflow and config files
May affect: none
Depends on: S1
Done when: `task workflows:scan:test` passes, and the scan of the repository names no `template-injection` and no `github-app` finding.
Evidence: `evidence/05-outside-facts/README.md` (what release-please does with the token, and the scope that library runs); `evidence/02-fixed-tree/README.md` (outside tool: what the scanner sees and does not see of a login line and of a token step)

### S4: The title check trigger and the cooldown on Go modules

Delivers: The title check has one trigger; The Go module entry has a cooldown
Seam: The workflow scan; The workflow and config files
May affect: none
Depends on: S1
Done when: `task workflows:scan:test` passes, and the scan of the repository names no `dependabot-cooldown` finding and no `dangerous-triggers` finding.
Evidence: `evidence/05-outside-facts/README.md` (the title check on the new trigger, and the required checks of `main`)

### S5: The OpenSpec lockfile, and the scan of the repository in both Lint jobs

Delivers: The package file names one exact version and the lockfile agrees; The OpenSpec jobs install from the lockfile; The install task reads the version from the package file; The repository has no finding; The pull request Lint job scans the repository; The push Lint job installs the scanner and scans the repository; The check task runs the scanner tests and the scan
Seam: The workflow scan; The workflow and config files
May affect: `.github/scripts/lint-config-check-test.sh`
Depends on: S2, S3, S4
Done when: `task workflows:scan` passes on the repository, `task openspec:check` passes with the OpenSpec CLI installed from the lockfile, and `task check` passes.
Evidence: `evidence/02-fixed-tree/README.md` (outside tool: the lockfile trial, and the scan that reports nothing with every fix); `evidence/04-library-check-openspec/sheet.md` (outside tool: the facts of the package); `evidence/05-outside-facts/README.md` (the two jobs named `Lint`)
