# Lint configuration and moving golangci-lint

Covers the linters and limits in `.golangci.yml`, and the steps to move the golangci-lint version
without breaking the offline config check. It does not cover Go style; that is in `AGENTS.md`.

## Contents

- Highlights
- Where the version lives
- Moving the version
- The offline check
- Pitfalls
- Check before you finish

## Highlights

- `golangci-lint` runs in readonly module download mode.
- Key linters: `errorlint`, `errname`, `gocritic`, `gocyclo`, `gosec`, `revive`, `staticcheck`,
  `tparallel`, and `depguard` (the retired Kubernetes copy paths).
- `nolint` comments name the linter and give the reason.
- `gocyclo` threshold is 15. Refactor before complexity grows.
- Tests relax `dupl`, `errcheck`, `goconst` and `gosec`.
- `.golangci.yml` excludes `examples` from lint and format. It also lists `third_party`, `builtin` and
  `experiments` patterns; none of those directories existed on 2026-10-14.

## Where the version lives

`.golangci-lint-version` is the only place that names the version CI installs. The action reads it
through `version-file`, and no workflow sets `version`. The action's own configuration check stays
off (`verify: false`), because it downloads the schema from golangci-lint.run on every run, which
failed the required `Lint` job twice on 2026-10-08. The offline check below takes its place.

## Moving the version

Edit `.golangci-lint-version`. The linter carries its own configuration schema, so no other file
moves. The release must be built with a Go version that can read the Go of `go.mod`: an older build
refuses the module, or fails to load the standard library. Run `task lint` with the new release, and
keep the findings of an unchanged tree at zero.

## The offline check

`task lint:config` runs a script in `.github/scripts/`. CI's `Lint` jobs run the same script.
It checks, with no network, that:

- `.golangci-lint-version` and the workflows' use of the golangci-lint action agree;
- the installed golangci-lint is of the same minor line (a patch difference is allowed);
- `golangci-lint config verify` passes for `.golangci.yml`.

The linter runs with its proxy variables set to a closed local port, so a run that reaches for the
network fails at once. `task lint:config:test` is the scenario test of the script.

`task lint:config` needs a local golangci-lint of the same minor line.

## Pitfalls

- Setting `version` in a workflow: the version file is the only source.
- Turning `verify` back on in the action: it needs the network and failed the required job.
- Moving the version with a local golangci-lint of another minor line: the check refuses it.

## Check before you finish

- [ ] `task lint:config` and `task lint:config:test` pass.
- [ ] `task lint` passes.
