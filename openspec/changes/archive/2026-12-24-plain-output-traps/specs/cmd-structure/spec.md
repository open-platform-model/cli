## ADDED Requirements

### Requirement: Build says when a flag or a folder does less than it seems

`opm module build` and `opm instance build` SHALL warn that `--out-dir` has no effect without `--split`, and SHALL warn after a split that names the manifest files of the output directory that this build did not write. Neither is refused.

#### Scenario: --out-dir alone

- **WHEN** a build is given `--out-dir` without `--split`
- **THEN** it warns and prints the manifests to standard output

#### Scenario: Older files stay

- **WHEN** a split writes into a folder that holds another `.yaml` file
- **THEN** it warns and names that file

### Requirement: A directory that is no module is said in plain words

A command that loads a module or instance from a directory with no `cue.mod/module.cue` at or above it SHALL name the directory, what is missing and the command that creates it.

#### Scenario: Empty folder

- **WHEN** `opm module build` runs in an empty folder
- **THEN** it says the folder is not a module and names `opm module init`
