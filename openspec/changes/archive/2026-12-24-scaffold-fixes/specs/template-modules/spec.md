# Spec Delta

## ADDED Requirements

### Requirement: Init refuses a name that cannot work

`opm module init` SHALL refuse with exit 2, before any registry access, a path whose last segment is a CUE keyword, is `identity` or has more than 63 characters, and a path whose major has a leading zero, and SHALL say which rule was broken.

#### Scenario: A keyword name is refused

- **WHEN** `opm module init example.com/modules/if@v0` is run
- **THEN** the command exits 2 and says that `if` is a CUE keyword

### Requirement: Init does not create a module inside the current one

Without `--dir`, `opm module init` SHALL NOT scaffold a new module below a current directory that holds `identity/identity.cue`, and SHALL refuse with exit 2, naming `--dir`. A plain CUE module in the current directory is no obstacle, unless its `cue.mod/module.cue` already names the path given: init SHALL then refuse with exit 2 and name `--dir .` as the repair. The repair hints SHALL name the directory under repair with `--dir`.

#### Scenario: A path argument inside a module

- **WHEN** a module directory is current and `opm module init <path>` is run without `--dir`
- **THEN** the command exits 2 and writes nothing

#### Scenario: A plain CUE module is current

- **WHEN** the current directory holds `cue.mod/module.cue` of another path and no `identity/identity.cue`
- **THEN** `opm module init <path>` scaffolds as before

#### Scenario: The repair hint

- **WHEN** a tree disagrees with itself about its path
- **THEN** the hint is a command that repairs that tree

## MODIFIED Requirements

### Requirement: `opm mod init <new-module-path> [template]` fetches the template module, copies its source tree and re-identifies it to the new path, leaving metadata untouched

`opm mod init <new-module-path> [template]` SHALL fetch the template module, copy its source tree, and re-identify it to the new path: the `cue.mod` `module:` line, the identity package's `ModulePath` (with `Version` set to the initial version as a plain string literal), every literal self-import, and every package clause (renamed to the new snake leaf). Metadata SHALL be untouched, it derives from the identity package.

#### Scenario: Scaffold identity is a literal

- **WHEN** a module is scaffolded by `opm mod init`, or repaired so that init creates its `identity/identity.cue`
- **THEN** its `identity/identity.cue` declares `Version` as a plain literal with no default arm and no `#VersionType`
- **AND** a fresh scaffold declares `Version: "0.1.0"` on a `@v0` path, and `Version: "<major>.0.0"` on a higher major
- **AND** `opm module build` on the result passes the loader shape gate
