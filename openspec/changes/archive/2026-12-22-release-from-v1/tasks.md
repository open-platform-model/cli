# Tasks

## 1. Release line check

- [x] 1.1 Add the release line script and its test under `.github/scripts/`.
- [x] 1.2 Run both in the `lint` job of `pr.yml` and the test in `task check`.
- [x] 1.3 Add the `release-line` job of `release.yml` before release-please.

## 2. Release from v1

- [x] 2.1 Run `release.yml` on `v1`: release-please target branch, templates, goreleaser, notify.
- [x] 2.2 Give `latest` and GitHub's Latest mark only to the highest final version.
- [x] 2.3 Start the docs bundle on `main` for a release on `v1`.
- [x] 2.4 Run the pull request workflows and cite lint for `v1`.

## 3. Docs

- [x] 3.1 Describe the `v1` branch in `AGENTS.md`, `references/` and `README.md`.
