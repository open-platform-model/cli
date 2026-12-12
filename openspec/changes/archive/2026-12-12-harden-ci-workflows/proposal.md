# Proposal

## Why

The cli releases 1.0.0 soon, and its CI workflows still hold 30 findings that a workflow scanner reports. Seventeen checkouts leave the token of their job on disk. Three registry logins paste the token and the actor name into script text, in jobs that hold `packages: write`. The token of the release App can do everything that the App may do. The pull request title check runs on `pull_request_target`. Dependabot moves a Go module with no waiting time. CI installs the OpenSpec CLI with 65 packages that no lockfile holds. No check runs a scanner today, so a fixed finding can come back unseen. The owner decided that every scanner finding is fixed before 1.0.0 and that the scanner runs on every pull request (tracker: open-platform-model/.github issue 38).

## What Changes

- The workflow scanner zizmor, at one exact version, scans the workflows and the Dependabot config through a new task, `task workflows:scan`. It runs offline. Any finding fails it.
- Both jobs named `Lint` run the scan: the `lint` job of `pr.yml`, with the tests of the scanner config, and the `lint` job of `ci.yml`. `Lint` is a required check of `main`. `task check` runs the tests and the scan too.
- One config file, `.github/zizmor.yml`, holds every exception with its reason. There are two: the docs-kit workflow may be pinned by release tag, and the cascade gates workflow may run on `pull_request_target`.
- Every checkout sets `persist-credentials: false`. No job of the cli pushes with git, so no job needs the stored credential.
- The three registry logins take the token and the actor name from `env:`.
- The step that mints the release App token names this repository and two permissions, `contents: write` and `pull-requests: write`.
- The pull request title check moves from `pull_request_target` to `pull_request`. Its types, its read-only grant and its rules for a title stay.
- Dependabot waits seven days before it proposes a new Go module version, as it does for an action.
- CI installs the OpenSpec CLI with `npm ci` from a lockfile in `.github/openspec/`. `task openspec:install` reads its version from the same folder.
- The commands affected are tasks only: `task workflows:scan`, `task workflows:scan:install` and `task workflows:scan:test` are new, and `task check` and `task openspec:install` change. No `opm` command and no Go package changes.

## User stories

- As the owner, I want a pull request that adds an unsafe workflow form to fail a required check, so that a fixed finding cannot come back unseen.
- As the owner, I want the release App token to reach only this repository, so that a fault in the release job cannot touch another repository.
- As a reviewer, I want every scanner exception in one file with its reason, so that I can see what the repo accepts and why.
- As a contributor, I want one task that runs the same scan as CI, so that I see a finding before I push.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `workflow-security`: eight added requirements. The workflow scanner runs in both `Lint` jobs. The scanner is pinned and checked before it runs. The scanner exceptions stand in one config file. No checkout stores its credential. No run step expands a secret or the actor name in its script text. The release App token is limited to this repository and to two permissions. The title check runs on `pull_request`. CI installs the OpenSpec CLI from a committed lockfile. No existing requirement changes.
- `repo-automation`: one added requirement. Dependabot waits seven days on Go modules. No existing requirement changes.

## Impact

**SemVer: no release.** No Go file changes, and no user of `opm` is affected. The commits of the build have the type `ci` or `test`, which release-please hides in this repo, so the pull request title has the type `ci`. After GA the class would be the same. No change is breaking.

**Files:** `Taskfile.yml`, `.github/zizmor.yml` (new), `.github/openspec/package.json` and `package-lock.json` (new), `.gitignore`, `.github/dependabot.yml`, eight files under `.github/workflows/` (`cascade-task.yml`, `ci.yml`, `e2e-cluster.yml`, `labels.yml`, `pr.yml`, `pr-title.yml`, `publish-fixtures.yml`, `release.yml`; `docs.yml` and `cascade-gates.yml` stay as they are), `.tasks/workflows-scan-test.sh` with its fixture trees (new), `AGENTS.md`, `CONTEXT.md` and a new file under `references/`.

**New tool:** zizmor 1.33.1 runs in CI and in `task check`. A machine that runs `task check` needs that version on `PATH`. The install task covers linux amd64.

**Complexity (Principle VII):** the change adds one tool, one lockfile and about twenty shell tests. The tool is the check that the owner asked for. The lockfile is the fix that the scanner asks for on the OpenSpec install. The tests show that each rule still refuses and each exception still holds after a version bump of the tool.

**Release path:** three jobs that publish change their checkout and their login step, and the release-please job gets a narrower token. No test can run them. The first push to `main` after the merge runs release-please, and the next beta release runs the three publishing jobs. The design says what was read and what is not proven.

**Open pull requests:** four Dependabot pull requests touch workflow files (404, 405, 407, 409). Each changes a `uses:` line, and this change edits none of those lines, but its new `with:` blocks stand beside the `setup-go` lines of 404, so the two can conflict in git. This change does not merge, close or edit them. No other OpenSpec change is active in the repo.

## Enhancement

None.
