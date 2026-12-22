# Design

## Context

release-please, goreleaser, the cascade notify and the docs bundle assume the default branch.

## Decisions

- **One workflow file for both branches.** `v1` is named explicitly, never as a pattern, so another
  branch name never gets a key or a write token. A fix to the workflows moves between the branches as a
  cherry-pick.
- **The line check is a job of its own** with `contents: read` and no Environment, so a refusal happens
  before any key is read. The same script runs in the required `Lint` job against the base branch.
- **`latest` is computed from the tags** of the repository, in the goreleaser job, and passed to
  goreleaser as `RELEASE_LATEST`. `release.make_latest` and the image tag template read it. A run
  without the variable fails, so the mark is never given by default.
- **Docs bundles publish from `main` only**, because the publish workflow refuses any other ref. A job
  with `actions: write` alone dispatches `docs.yml` on `main`.
- **The notify job runs on `v1` too.** The wiring-check values file holds its new `if:`.

## Risks

- The dispatched docs run is a separate run: a failure there does not fail the release run.
- The `release` and `cascade` Environments must admit `v1`, and `v1` needs the protection of `main`,
  before its first release. These are repository settings, outside this change.
