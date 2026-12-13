# Open work of the repo beside this change

Read on 2026-12-12 with `gh pr list` and `gh pr view` (read only), `openspec list --json` and `git diff --stat` of the local branches against `main`.

## Question

Does an open pull request, or an active change, touch the comparator package or the publish gate?

## What is open

| Pull request | Branch | What it touches |
| --- | --- | --- |
| 392 | the release-please branch, `chore(main): release 1.0.0-beta.14` | the manifest and the changelog |
| 389 | `deps/cascade`, `fix(deps)`: the controller module and the opm catalog pins | `templates/`, the controller pin and CRDs, fixture and example `cue.mod` files |
| 413, 414, 415, 398, 397 | Dependabot, Go modules (`k8s.io/*`, `golang.org/x/term`, `golang.org/x/mod`) | `go.mod`, `go.sum` |
| 404, 405, 407, 409 | Dependabot, GitHub Actions | `.github/workflows/` |

No active OpenSpec change stands in `openspec/changes/`. No local branch with unmerged work changes `internal/compat/`, `internal/publish/compat.go` or their tests.

## Answer

No. This change edits `internal/compat/compat.go`, the tests of the two packages and its own change folder. None of the open pull requests touches those files. `golang.org/x/mod`, which the publish gate imports, moves only in `go.mod`.

No `tasks.md` of an entry in the enhancement store `opm-enhancements` names the comparator, a false refusal or the subsumption check (searched on the same day), so the change delivers no task line of an enhancement.

The merge of this change joins the pending release `1.0.0-beta.14`: pull request 392 is open because three `fix` commits have landed since `v1.0.0-beta.13`.
