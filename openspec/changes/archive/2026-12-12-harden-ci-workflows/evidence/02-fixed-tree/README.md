# The proposed edits on a copy of the tree

Outside tool: zizmor 1.33.1, Task 3 and npm 11, run on 2026-12-12 on a throwaway copy of the cli
tree at `origin/main` `bc8f1595` (`git archive` into a scratch folder, inside a new git repository).
The copy is not kept. The four `proposed-*.txt` files hold what was tried: they are drafts for the
reader, and the build writes the real files.

## The whole tree

| Step | Result |
| --- | --- |
| The scan of the unchanged tree | exit 14, 30 findings (`../01-scanner-run/README.md`) |
| The scan after the fixes, with no config file | exit 14, 5 findings: the trigger of `cascade-gates.yml` and the four calls of the docs-kit workflow by tag |
| The scan after the fixes, with the config file | exit 0, "No findings to report", 1 ignored |
| `bash .tasks/cascade/wiring-check.sh` with the scan steps in the `lint` job of `pr.yml`, after "Verify the docs-kit pins agree" | `cascade wiring: ok` |
| `bash .tasks/opm-docs.sh pin-check` | OK |
| `bash .github/scripts/lint-config-check.sh` | ok |
| `bash .github/scripts/lint-config-check-test.sh` | 2 of 30 cases fail, and the same 2 fail on the unchanged tree with the linter of this machine (2.11.3, the repo pins 2.11.4). The edits change no case |
| `task workflows:scan` with the scanner on `PATH` | exit 0 |
| `task workflows:scan` with no scanner on `PATH` | refused by the precondition, with the install hint |

The fixes that were applied to the copy:

- `persist-credentials: false` on the 17 checkouts that lack it.
- The three `docker login` lines take the token and the actor from `env:`.
- The App token step names `owner`, `repositories`, `permission-contents: write` and
  `permission-pull-requests: write`.
- `pr-title.yml` runs on `pull_request`.
- The `gomod` entry of `dependabot.yml` has `cooldown` with `default-days: 7`.
- The two installs of the OpenSpec CLI run `npm ci --ignore-scripts --prefix .github/openspec`.

## Small trees, each scanned by its path

Fifteen trees under `.tasks/workflows-scan/testdata/` inside the copy, each with its own `.github/`
folder, scanned under the config file of the copy:

| Tree | Result |
| --- | --- |
| A checkout with no `persist-credentials` | exit 13, `artipacked` |
| A checkout with `persist-credentials: false` | exit 0 |
| A `docker login` line with the token and the actor in the script text | exit 14, `template-injection` |
| The same line with both values in `env:` | exit 0 |
| The same line with the token in the script text and a fixed user name | exit 0: at the default level the scanner refuses the actor name in script text, and not a secret alone |
| An App token step with only the client id and the key | exit 14, `github-app` |
| An App token step with `owner`, `repositories` and two `permission-*` inputs | exit 0 |
| An App token step with one `permission-*` input and no repository | exit 0: the scanner does not ask for the repository |
| `npm install -g` of a package | exit 12, `adhoc-packages` |
| `npm ci --ignore-scripts --prefix <folder>` | exit 0 |
| `actions/checkout` at the tag `v7` | exit 14, `unpinned-uses` |
| A workflow on `pull_request_target`, file name `bad.yml` | exit 14, `dangerous-triggers` |
| A workflow on `pull_request_target`, file name `cascade-gates.yml` | exit 0, one finding ignored |
| A call of the docs-kit `publish.yml` at `v0.4.0` | exit 0 |
| A `dependabot.yml` with `gomod` and no cooldown | exit 13, `dependabot-cooldown` |

A scan of the root of the copy did not read these trees: it stayed at exit 0 with them in place.

## The lockfile of the OpenSpec CLI

In a scratch folder, a `package.json` with the one dependency `@fission-ai/openspec` at `2.1.1`
(`proposed-openspec-package.json.txt`):

| Step | Result |
| --- | --- |
| `npm install --package-lock-only --ignore-scripts` | writes `package-lock.json`, lockfile version 3, 67 packages, about 32 KB; no package of it has an install script |
| `npm ci --ignore-scripts --prefix <folder>` with the two files in that folder | installs, and `<folder>/node_modules/.bin/openspec --version` prints `2.1.1` |
