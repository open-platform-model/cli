# Proposal

## Why

The help of the cli shows `--version 1.0.4` as its example of a pinned release, for the module `opmodel.dev/modules/web_app`. That release is built on core major 2. The cli is built on core major 1 since 1.0.0-beta.15, so the example no longer runs as written.

The released cli 1.0.0-beta.18 shows it (the run is in `evidence/01-example-run/`):

- `opm module build opmodel.dev/modules/web_app --version 1.0.4 -f values.cue`, the example of `opm module build`, exits 2 with "render failed", because the release lists no core at major 1.
- `opm instance init web opmodel.dev/modules/web_app --version 1.0.4 -n demo --dir deploy/web`, the example of `opm instance init`, writes a package that `opm instance vet` refuses.
- The same two commands with `--version 1.1.0`, the first release of `web_app` on core major 1, exit 0, and the package passes `opm instance vet`.

The refusal of a malformed `--version` value ends with the same number: "e.g. v1 or 1.0.4".

The command reference of the docs site is generated from the help, so it shows the same stale example.

## What Changes

- `opm module build --help`: the text on `--version` and the example of a pinned release name `1.1.0`.
- `opm module apply --help`: the text on `--version` names `1.1.0`. Its example keeps `--version v1`, which names no release.
- `opm instance init --help`: the example of a pinned release names `1.1.0`.
- The refusal of a malformed `--version` value ends with "e.g. v1 or 1.1.0".
- No command, no flag, no exit code and no other text changes.

Not in this pull request, each with its reason:

- `README.md` names `1.0.4` twice. The pull request of the install page takes every release number out of the README, so this one leaves the file alone.
- The example `opm controller install --version 0.2.0` names a release of the controller module that exists. It changes when the cli pins version 1 of that module.
- Spec scenarios that say which releases a registry holds (`1.0.3`, `1.0.4`) state their own premise and stay true.

SemVer class: PATCH, a correction of texts. On the beta line it ships as 1.0.0-beta.19. The commit type is `fix`, because a help text is a Go string in the binary and reaches users, and the command reference of the site, only through a release.

## User stories

- As a user who reads `opm module build --help`, I want the example of a pinned release to run as written, so that I can copy it and get manifests.
- As a user who reads `opm instance init --help`, I want the example to write a package that passes `opm instance vet`, so that my first instance works.
- As a user whose `--version` value is refused, I want the refusal to show a form with a release that exists for this cli, so that the example does not send me to a refused build.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `published-module-resolution`: the example of a pin in the requirement on the forms of `--version` is `1.1.0`, and a new requirement says that the help shows a pinned release that is built on the core major of the cli.

## Impact

- Packages: `internal/cmd/module` (two files with help text), `internal/cmd/instance` (one), `internal/modref` (the refusal); four test files, none of them new.
- Commands: `opm module build`, `opm module apply` and `opm instance init` print another help text. Every command that takes `--version` for a published module prints another example in the refusal of a malformed value.
- Docs: the command reference is generated from the help at each build of the docs bundle. No page of the repo changes by hand.
- Dependencies: none moves.
- Release: 1.0.0-beta.19. The catalog and the controller pin the cli as their release tool, so the cascade opens a pin pull request in each after the release.
- Not proven by a test: that `web_app` 1.1.0 builds with the cli. That fact rests on the public registry, and the run in `evidence/01-example-run/` shows it for 1.0.0-beta.18.
