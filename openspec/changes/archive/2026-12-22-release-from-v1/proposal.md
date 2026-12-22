# Proposal

## Why

The cli needs fixes and minors for `1.x` after `main` holds the next major. Its release workflow runs on
`main` only, and every `latest` mark follows the newest release, whatever its major.

## What Changes

- `release.yml` releases from `main` and from a long-lived branch `v1`, with the same file.
- A release line check refuses a version that a branch may not release, on pull requests and before
  release-please.
- The image tag `latest` and GitHub's Latest mark go only to the highest final version.
- A release on `v1` starts the docs bundle on `main`.
- The pull request workflows also run for pull requests into `v1`.
- The cascade receiver, the fixture publish and the label sync stay on `main`.

No file of the cli binary changes, so the change releases nothing.

## User stories

- As a user of cli `1.x`, I want fixes after the next major starts, so that I can upgrade without a
  break.
- As a user of the newest major, I want `latest` to stay on it, so that a patch of an older major does
  not move me back.
