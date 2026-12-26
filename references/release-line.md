# Release line: stable line, breaking changes and release PRs

Covers the cli's stable line from `v1.0.0`, the beta line before it, how to change the line, how a
break is typed, and the gates a release PR passes. The design is in `RELEASING.md` at the workspace
root.

## Contents

- The line
- Release branches
- Changing the line
- Breaking changes
- Beta line
- Release PR gates
- Pitfalls
- Check before you finish

## The line

From `v1.0.0` the cli releases on a stable line from the branch `v1` (`prerelease: false` on the
package `.` in its `release-please-config.json`). On `main` the setting is `prerelease: true`, so the
first breaking change there gives `2.0.0-beta` and not `2.0.0`. Never cherry-pick that setting to `v1`.
On `v1`:

- A `feat` proposes the next minor, `fix` and the other releasing types the next patch, and `!` in
  the PR title the next major.
- The controller ceiling gate compares MAJOR.MINOR: the cli refuses a controller whose MAJOR.MINOR is
  newer than its own. A user who upgrades the controller to a new minor also needs a cli of that
  minor.

The cli and the controller it installs share their MAJOR.MINOR from `1.5` on: the pinned controller
module must deploy a controller of the MAJOR.MINOR of the cli version that is released next (a
`release-as` in `release-please-config.json` when set, else the manifest). `hack/controller-pin
--check` refuses a release PR that does not; a patch may differ. `hack/controller-pin select` takes
the same version as its upper bound.

From `1.6` on the library shares the number too: the library, the controller and the cli always have
the same MAJOR.MINOR, and only the last number may differ. When one of them goes to a new minor, all
three do, in the order library, controller, cli. No check enforces the library part.

What follows from the rule:

- The controller goes first. A new minor or major of the cli needs a published controller release and
  module of that number, also when the controller has no change (give it a `release-as`).
- A patch of the cli alone is fine while the pin is of the same MAJOR.MINOR. The pin need not move.
- Once a branch pins a controller of a new minor, it releases no cli of the earlier minor any more.
- The first release of the next major (the first break on `main`) is refused until a controller of
  that MAJOR.MINOR is published and pinned there.

## Release branches

`release.yml` is one file for `main` and `v1`, and release-please works on the branch that was pushed.
`v1` releases the fixes and minors of cli `1.x`.

- The release line script in `.github/scripts/` refuses a version that the branch may not release:
  `v1` releases major 1 only, and `main` releases no major that has a `v<major>` branch. It runs in
  `pr.yml`'s `Lint` job against the base branch, and in `release.yml` before release-please. So once
  `v1` exists, `main` releases nothing until its first breaking change. Local: `task
  release:line:check BRANCH=v1`.
- The image tag `latest` and GitHub's Latest mark go only to the highest final version, so a `1.x`
  release never takes them from a higher major. The major image tag `v1` moves with every stable
  `1.x` release.
- Docs bundles publish from `main` only. A release on `v1` starts `docs.yml` on `main` with its tag.
- The cascade receiver and the fixture publish run on `main` only. Move a pin on `v1` by hand.

## Changing the line

A line change is a `release-as` key in `release-please-config.json`, landed by a normal PR. Remove it
before any later release PR merges, because release-please re-applies it on every run while it stays.

The key takes effect only once a releasable (visible-type) commit has landed since the last release.
A hidden-type key PR alone opens no release PR. So the key PR is itself of a releasable type, or it
lands after a releasable commit since the last release.

A `Release-As:` footer never reaches `main` under the `BLANK` squash message (see `RELEASING.md`, owner
settings).

## Breaking changes

- A break is allowed only as a `!` in the PR title (`feat!:`). That title is the squash commit title
  and the CHANGELOG entry.
- Merge by squash only, and give a one-commit PR's commit subject the same `!`. Reason: a merge
  commit would carry no `!` title. The owner merge settings are in `RELEASING.md`.
- The migration note goes in the PR body, and in the user docs when users need it to upgrade.
- Whoever merges the release PR edits its `CHANGELOG.md` by hand to carry the note, as the last step
  before merging. Redo the edit if anything landed on `main` since: release-please rebuilds the
  release PR and drops it.
- Stable lines (`opmodel.dev/catalogs/opm@v4` and the module fleets) keep normal SemVer: a break is a
  new major. A core beta break that would force a catalogs/opm major needs owner sign-off.

## Beta line

The rules of this section held up to `v1.0.0`, while the cli released on the `1.0.0-beta.N` line.
From its first beta the cli, with `opmodel.dev/core@v2`, the library and opm-controller, was on the
path to GA.

- A break advanced the `-beta.N` counter. It never moved the module path to a new major.
- An opm-controller `feat!` that the released cli could not drive merged only after the cli release
  that could drive it. No minor or major hop during beta: never a `release-as` of `1.1.0-beta.1` or
  beyond. The controller ceiling gate refused nothing inside the `1.0` line.
- GA dropped the suffix: `prerelease: false` plus a visible carrier commit per package, in dependency
  order.

## Release PR gates

- Release PRs must pass the release-pin gate: `task deps:release-check`, run in CI's `Lint` job on
  release-please branches. Its step 5 runs `go run ./hack/controller-pin --check`, so the pinned
  controller module must be published and `PinnedControllerVersion` must be the controller release it
  states.
- The required check `E2E (kind, embedded operator)` runs the cluster-backed e2e suite on every
  release PR, even when no path filter matches.
- The release-pin gate also refuses a release whose docs pins lack a bundle in
  `ghcr.io/open-platform-model/docs`: a cli release must not merge before core, the library and
  opm-controller have bundles for every version it pins.
- `RELEASING.md` describes the gates.

A broken release is fixed by the next release, with a Go `retract` when the broken version must not be
selected. A published GitHub Release is never deleted. A draft release is finished with the release
workflow's manual run. Only the owner deletes a duplicate or tagless draft (runbook in
`.github/workflows/release.yml`).

## Pitfalls

- Leaving the `release-as` key after the release: the next release PR re-applies it.
- Landing the `release-as` key as a hidden type with nothing releasable before it: no release PR
  opens.
- Typing a break `feat:` or `fix:` without `!`: it ships as a normal change.
- Writing `Release-As:` in a commit footer: it does not reach `main`.
- Editing the release PR's CHANGELOG and then merging other work: the edit is dropped. Redo it.

## Check before you finish

- [ ] A `release-as` key, if added, is on a releasable commit and has a removal planned.
- [ ] A break has `!` in the PR title and a migration note in the PR body.
- [ ] The release PR's CHANGELOG carries the note after the last rebuild.
