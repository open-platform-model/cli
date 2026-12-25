# Spec Delta

## MODIFIED Requirements

### Requirement: pull refuses to overwrite by accident

If `<dir>` exists and is not empty, the command SHALL refuse with the general error code unless `--force` is given. With `--force` it SHALL write `cue.mod/module.cue` and `platform.cue` and SHALL delete nothing. `--force` SHALL default to false.

#### Scenario: A non-empty target is refused

- **WHEN** `<dir>` holds files and `--force` is absent
- **THEN** the command fails naming the directory and the flag, and writes nothing

#### Scenario: Force on a folder with other files

- **WHEN** `<dir>` holds other files, neither of the two files, and `--force` is given
- **THEN** the command SHALL add the two files and every other file SHALL stay

## ADDED Requirements

### Requirement: pull replaces only the files of an earlier pull

An existing `platform.cue` SHALL be replaced only when its first line is the generated marker, and an existing `cue.mod/module.cue` only beside such a `platform.cue` and with a module path under `opmodel.dev/platforms/`. Else, or when `cue.mod` or a file is a link or of another type, the command SHALL name the path, say that nothing was changed, exit with the validation code and write nothing.

#### Scenario: An earlier pull is refreshed

- **WHEN** `<dir>` holds an earlier pull and `--force` is given
- **THEN** the two files SHALL be written again

#### Scenario: A file of the user is in the way

- **WHEN** `<dir>` holds a `platform.cue` without the marker and `--force` is given
- **THEN** the command SHALL exit 2 and `<dir>` SHALL be unchanged

#### Scenario: A link is in the way

- **WHEN** `platform.cue`, `cue.mod/module.cue` or `cue.mod` is a symbolic link
- **THEN** the command SHALL exit 2, and the link and its target SHALL be unchanged
