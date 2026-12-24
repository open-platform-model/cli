## ADDED Requirements

### Requirement: Tidy refuses a directory that is not a module root before any registry access

A directory with no `cue.mod/module.cue`, or a path that is a file, SHALL be refused with exit 2 before any registry access, and a path that does not exist with exit 5. The refusal names the path; for `opm module tidy` on an existing directory without `cue.mod`, it also points at `opm module init`.

#### Scenario: Not a module root

- **WHEN** `opm module tidy ./sub` names a directory with no `cue.mod/module.cue`, even when a parent directory has one
- **THEN** the command exits 2 naming the absolute path it checked, and no file anywhere is written

#### Scenario: A path that does not exist

- **WHEN** tidy is given a path that does not exist
- **THEN** it exits 5 naming the path

### Requirement: Tidy exit codes follow the failure

`opm module tidy` and `opm catalog tidy` SHALL exit 0 when tidied, already tidy or check passed; 1 for a dependency that does not resolve; 2 when not tidy under `--check` or not a module root; 3 when the registry cannot be reached or fails; 4 when it refuses access; 5 for a path or a dependency version that does not exist.

#### Scenario: Exit codes by outcome

- **WHEN** `opm module tidy` or `opm catalog tidy` ends
- **THEN** the exit code is the one that fits the outcome

## REMOVED Requirements

### Requirement: Tidy refuses a path that is not a module root with exit 2 before any registry access

**Reason**: A path that does not exist is not found, exit 5, in every command.

**Migration**: see the requirement that replaces it and the upgrade note.

### Requirement: Tidy exit codes are 0 tidied, already tidy or check passed, 1 resolution or registry failure and 2 not tidy or not a module root

**Reason**: Registry failures have the codes every command gives them.

**Migration**: see the requirement that replaces it and the upgrade note.
