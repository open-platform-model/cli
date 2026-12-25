# Spec Delta

## REMOVED Requirements

### Requirement: `opm config init` writes no platform module or platform file

**Reason**: `init` no longer removes the legacy file.
**Migration**: Delete a legacy `~/.opm/platform.cue` yourself.

### Requirement: `opm config vet` fails on a leftover legacy `~/.opm/platform.cue`

**Reason**: No command reads the file, so it is no failure.
**Migration**: None.

## ADDED Requirements

### Requirement: `opm config init` writes no platform and deletes no file

`opm config init` SHALL NOT write a platform module or platform file and SHALL NOT delete any file. It SHALL leave a `~/.opm/platform/` directory and a data-only `~/.opm/platform.cue` as they are. For the latter it SHALL print one notice that no command reads the file and that the user can delete it.

#### Scenario: An existing platform directory is left alone

- **WHEN** `opm config init --force` is run and `~/.opm/platform/` exists from an earlier release
- **THEN** the directory and its contents SHALL be unchanged afterwards

#### Scenario: A legacy platform file is left alone

- **WHEN** `opm config init --force` is run and a data-only `~/.opm/platform.cue` exists
- **THEN** the file SHALL remain, and the output SHALL name it in a notice

### Requirement: `opm config vet` names a leftover legacy platform file and passes

A data-only `~/.opm/platform.cue` SHALL NOT fail `opm config vet`. The command SHALL print one notice that no command reads the file and that the user can delete it.

#### Scenario: A legacy platform file is a notice

- **WHEN** `opm config vet` is run with a valid config and a data-only `~/.opm/platform.cue`
- **THEN** it SHALL exit 0 and name the file

### Requirement: `--force` replaces a named file only when it is an opm config

A file named by `--config` or `OPM_CONFIG`, other than the default path, SHALL be replaced only when it has the package clause `config` or starts with `// OPM CLI Configuration`. Else `init` SHALL name the file, change nothing and exit 2. At the default path any regular file may be replaced.

#### Scenario: A file of something else is named

- **WHEN** `opm config init --config <file> --force` names a file of another package
- **THEN** it SHALL exit 2 and `<file>` SHALL be unchanged

#### Scenario: A broken default config

- **WHEN** `opm config init --force` is run and the default config file does not parse
- **THEN** it SHALL be replaced

### Requirement: `--force` saves the old config before it replaces it

Before `init` replaces a config file with other content, it SHALL save the old content with mode 0600 to the first free name of `<file>.bak`, `<file>.bak.1`, `<file>.bak.2` and print that path. It SHALL NOT replace an earlier copy. When the content is equal, it SHALL save none.

#### Scenario: A copy exists already

- **WHEN** `<file>.bak` exists and `--force` replaces `<file>`
- **THEN** the old content SHALL be in `<file>.bak.1` and `<file>.bak` SHALL be unchanged

### Requirement: `opm config init` writes a linked config behind the link

When the config path is a symbolic link, `init` SHALL write the file that the link points to and SHALL keep the link.

#### Scenario: A linked config

- **WHEN** `--force` runs on a config path that is a link to an opm config
- **THEN** the link SHALL remain and its target SHALL hold the new config

## MODIFIED Requirements

### Requirement: `opm config init` writes the config file that was named

`opm config init` SHALL write the file of `--config`, else of `OPM_CONFIG`, else `~/.opm/config.cue`, creating its directory, and SHALL change no other file but a saved copy. A leading `~` SHALL name the home directory. An existing named file SHALL need `--force`, and SHALL also be an opm config.

#### Scenario: A named file is written

- **WHEN** `opm config init --config <file> --force` is run
- **THEN** `<file>` is written
- **AND** `~/.opm/config.cue` is unchanged

### Requirement: The legacy platform file rules apply to the default config path only

The legacy `platform.cue` notices of `opm config init` and `opm config vet` SHALL apply beside the default config file only: a `platform.cue` beside another config file is the user's own.

#### Scenario: A platform file beside a named config file is kept

- **WHEN** `opm config init --config <dir>/config.cue` runs and `<dir>/platform.cue` exists
- **THEN** `platform.cue` is kept, and `opm config vet --config <dir>/config.cue` passes
