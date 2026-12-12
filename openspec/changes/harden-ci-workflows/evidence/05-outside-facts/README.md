# Facts read outside the repository

Read on 2026-12-12 with read-only calls. Nothing here was run against GitHub with a write.

## The required checks of `main`

The repository ruleset of `main` requires two checks, `Lint` and `E2E (kind, embedded operator)`. A
pull request is required, with no approval, and squash is the only merge method. The org workflow
`mention-guard` is required too. The title check (`Validate Conventional Commit title`) is not
required. The default workflow token is read-only.

Two jobs carry the name `Lint`: the `lint` job of `pr.yml` (on a pull request into `main`) and the
`lint` job of `ci.yml` (on a push to any branch). Which of two check runs of one name GitHub takes
for the required check was not read.

## The title check under the `pull_request` trigger

- The action (`amannn/action-semantic-pull-request` at commit `48f25628`, v6.1.1, the same commit as
  in library) builds its client from `GITHUB_TOKEN` (`src/index.js:24`) and reads the pull request
  with `pulls.get` (`:42`). `pulls.listCommits` (`:83`) and the commit status (`:142`) belong to
  options that this repository does not set.
- Its README says that a pull request from a fork fails under `pull_request`. The GitHub docs say
  that a workflow which a fork starts through `pull_request` gets a read-only `GITHUB_TOKEN`. The
  workflow asks for `pull-requests: read` only, and the repository is public.
- Under `pull_request` the workflow file comes from the merge commit of the pull request, so a pull
  request that edits `pr-title.yml` is checked by its own copy of the file.
- Not proven by a run: a pull request from a fork after the move. None of the last 300 pull requests
  of the cli came from a fork.

## A job with no stored credential

- No workflow step and no script under `.github/scripts/`, `.tasks/` or `hack/` runs `git push`,
  `git clone` or `git pull`.
- `pr.yml:80` runs `git fetch --no-tags --depth=1 origin "$BASE_SHA"` in the `lint` job. The
  repository is public: the same fetch of one commit by its SHA, with no credential and no git
  config, ended with exit 0 on 2026-12-12. The step only warns when the fetch fails.
- `.github/scripts/release-pin-check.sh:49` runs `git ls-remote` on a full `https://` address with
  no prompt, on public repositories.
- GoReleaser takes its token from the `GITHUB_TOKEN` environment variable, which the step sets. Its
  docs (the page on GitHub Actions) name `contents: write` and `packages: write` as what it needs.
  Its git commands read the local clone: the tag at `HEAD` and the address of the remote
  (`git ls-remote --get-url`, which reads the config and opens no connection). Read in its docs and
  source, not run: the next release shows it.
- `task -x deps:cascade:test` works in sandboxes that it makes itself, and reaches GitHub only
  through the resolver, which uses no credential.

## The scope of the release App token

Library scoped the same step on 2026-10-04 (its pull request 181): `owner`, `repositories`,
`permission-contents: write` and `permission-pull-requests: write`. Library has cut its releases
with that token since. The cli's release-please also creates the tag itself and a draft release,
both under `contents: write`. Not proven for the cli by a run: the first push to `main` after the
change runs release-please with the scoped token.

## The open pull requests of the cli

| Number | Title | Files of this change that it touches |
| --- | --- | --- |
| 409 | `ci: bump actions/setup-node from 7.1.0 to 7.2.0` | `ci.yml`, `pr.yml`: the `uses:` line of setup-node |
| 407 | `ci: bump amannn/action-semantic-pull-request from 6.1.1 to 6.1.4` | `pr-title.yml`: the `uses:` line |
| 405 | `ci: bump actions/create-github-app-token from 3.3.0 to 3.4.0` | `release.yml`: the `uses:` line of the App token step |
| 404 | `ci: bump actions/setup-go from 7.0.0 to 7.1.0` | six workflows: the `uses:` line of setup-go, which follows the checkout in most jobs |
| 398, 397, 395, 394, 393, 392, 389 | five Go module bumps, the release pull request, the cascade pull request | none |

This change edits no `uses:` line of those four actions. Its new `with:` block of a checkout stands
directly above the setup-go line in most jobs, so 404 and this change can conflict in git. Whichever
lands second is brought up to date: Dependabot does that for its own pull request.

## The scanner of October

The review notes of October name the scanner as zizmor. Nobody ran it then: the list of findings
came from reading the workflows. The first real run is in `../01-scanner-run/`.
