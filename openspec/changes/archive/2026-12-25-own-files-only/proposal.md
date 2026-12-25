## Why

Several commands could delete or replace a local file that `opm` did not write. `opm platform pull --force` deleted the whole target folder. `--split` and `config init` overwrote files, `config init` deleted a `platform.cue`, a failed `module init` removed its target, and an edit of a linked file left the real file old.

## What Changes

- `opm` deletes or replaces a local file only when it can show that it wrote it, or when the user asked it to edit that file. In other cases it refuses before it writes, and names the file.
- `platform pull --force` writes two files and deletes nothing.
- `--split` replaces only a file that holds the same object.
- `config init --force` saves a copy first, and replaces a named file only when it is an opm config.
- `config init` leaves a legacy `platform.cue`, and `config vet` passes with a notice.
- `module init` builds in a staging folder and leaves an existing target alone.
- An edit of a linked file writes the file behind the link.

SemVer: MINOR.

## User stories

- As a user, I want `opm` to leave my files alone, so that a wrong path or flag does not destroy work.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform-pull`: what `--force` does.
- `cmd-structure`: which files a split replaces.
- `config-commands`: `--force`, links and the legacy `platform.cue`.
- `template-modules`: what `module init` removes.
- `flag-conventions`: the meaning of `--force` on `platform pull` and `config init`.
- `authoring-commands`, `registry-login`: linked files.

## Impact

`internal/fsatomic` (new), `internal/cmd/platform`, `internal/cmd/config`, `internal/cmd/module`, `internal/output`, `internal/scaffold`, `internal/instinit`, `internal/cueedit` and `internal/dockercfg`.
