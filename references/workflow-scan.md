# Workflow scan and the OpenSpec CLI pin

Covers the scan of the workflows and the Dependabot config with zizmor, how to install the scanner,
what a red scan step means, how to add an exception, and how to move the scanner or the OpenSpec CLI.
It does not cover the cascade wiring check; that is in `references/cascade-wiring.md`.

## Contents

- What the scan is
- Install the scanner
- A red scan step
- Add an exception
- Move the scanner
- Move the OpenSpec CLI
- Pitfalls
- Check before you finish

## What the scan is

`task workflows:scan` runs zizmor offline over the workflows and `.github/dependabot.yml` under the
config `.github/zizmor.yml`. Any finding fails the task. `DIR=<tree>` scans another tree under the
same config. `task workflows:scan:test` tests the config, the two tasks and the workflow files.

- The pull request `Lint` job installs the scanner, runs `task workflows:scan:test`, then
  `task workflows:scan`.
- The push `Lint` job installs the scanner and runs `task workflows:scan`.
- `task check` runs both tasks.

The scanner version and the sha256 of its archive are the vars `ZIZMOR_VERSION` and `ZIZMOR_SHA256`
in `Taskfile.yml`. The scan task refuses a scanner of another version.

## Install the scanner

`task workflows:scan:install DIR=<folder on PATH>` downloads the pinned release for linux amd64,
checks the archive against `ZIZMOR_SHA256` before it unpacks anything, and leaves `zizmor` in the
folder. On another platform, install that exact version by other means.

## A red scan step

The step output names the audit and the file. Fix the workflow; do not add an ignore comment
(`zizmor: ignore`), because the tests refuse one. Typical causes: an action pinned by a tag instead
of a full commit SHA, a checkout without `persist-credentials: false`, a secret or the actor name
expanded inside script text (pass it through `env:`), an App token step that names no repository or
permission, a package installed outside a lockfile, a Dependabot entry with no cooldown, a
`pull_request_target` trigger.

## Add an exception

An exception is a line in `.github/zizmor.yml` with its reason in a comment, together with a delta of
the requirement on scanner exceptions in the `workflow-security` spec. The config holds two
exceptions today: the docs-kit workflow pinned by release tag, and `cascade-gates.yml` on
`pull_request_target`. The scan tests fail on any other exception.

## Move the scanner

Edit `ZIZMOR_VERSION` and `ZIZMOR_SHA256` in `Taskfile.yml` in one commit, with the checksum taken
from the release page. Use `task workflows:scan:install`, then `task workflows:scan` and
`task workflows:scan:test`. A new version can report new findings on an unchanged tree: the same pull
request fixes them or adds the exceptions with a spec delta.

## Move the OpenSpec CLI

CI and `task openspec:install` read the version from `.github/openspec/package.json`, and CI installs
from the lockfile next to it. To move the version:

1. Edit the version of `@fission-ai/openspec` in the package file. Use an exact version.
2. In `.github/openspec/`, run `npm install --package-lock-only --ignore-scripts`.
3. Commit both files.

## Pitfalls

- Editing the package file without the lockfile: `npm ci` fails in CI.
- Running `npm install` without `--ignore-scripts` in `.github/openspec/`.
- Moving only `ZIZMOR_VERSION`: the checksum check then fails.
- A scanner of another version on `PATH`: the scan task refuses it.

## Check before you finish

- [ ] `task workflows:scan:test` and `task workflows:scan` pass.
- [ ] `task cascade:wiring:check` passes after a workflow edit.
- [ ] A new exception has its reason in the config and its spec delta.
