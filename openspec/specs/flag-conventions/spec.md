# flag-conventions Specification

## Purpose
Fixes the meaning of the flags and exit codes that several `opm` commands share, so that a script written against one command reads the same on every other: what `--force` and `--yes` do, how a deprecated flag behaves, which exit code a usage error has, and which commands print machine-readable output with `-o`/`--output`.

## Requirements

### Requirement: Every confirming command accepts yes

Every command that asks the user to confirm an action SHALL accept `--yes` with the shorthand `-y`, default false, and with it SHALL NOT prompt. Today these are `opm instance delete` and `opm module init`. `--yes` SHALL NOT bypass any refusal: the controller guards of `opm instance delete` hold with it.

#### Scenario: Instance delete with yes does not prompt

- **WHEN** `opm instance delete jellyfin -n media --yes` is run
- **THEN** the command SHALL NOT print a confirmation prompt and SHALL NOT read standard input

#### Scenario: Short form

- **WHEN** `opm instance delete jellyfin -n media -y` is run
- **THEN** the command SHALL behave as with `--yes`

### Requirement: Instance delete keeps force as a deprecated alias of yes

`opm instance delete --force` SHALL keep skipping the confirmation prompt, exactly as `--yes` does. The flag SHALL NOT appear in the command's help, and its use SHALL print one line on standard error that says `--force` is deprecated and names `--yes`. The exit code and the standard output of the command SHALL be those of the same run with `--yes`.

#### Scenario: Old spelling still skips the prompt

- **WHEN** `opm instance delete jellyfin -n media --force` is run
- **THEN** the command SHALL NOT prompt
- **AND** standard error SHALL carry one line saying that `--force` is deprecated and naming `--yes`

### Requirement: A usage error exits 1 and the root help documents the exit codes

A usage error SHALL exit with code 1 and print the error on standard error: an unknown command or flag, a flag value of the wrong type, flags that exclude each other, or a wrong argument count. `opm --help` SHALL print the exit code table of the cli and say that a command's own help states where it differs.

#### Scenario: Unknown flag

- **WHEN** `opm version --bogus` is run
- **THEN** the process SHALL exit 1 and standard error SHALL name the unknown flag

#### Scenario: Unknown command

- **WHEN** `opm nosuchcommand` is run
- **THEN** the process SHALL exit 1

#### Scenario: Missing argument

- **WHEN** `opm instance build` is run without its positional argument
- **THEN** the process SHALL exit 1 and nothing SHALL be rendered

#### Scenario: Root help carries the table

- **WHEN** `opm --help` is run
- **THEN** the output SHALL contain a section named `Exit codes` that lists the codes 0 to 5 with their meanings

#### Scenario: Exit code table

- **WHEN** `opm --help` is run
- **THEN** it lists 0 success; 1 general error, usage errors included; 2 broken input, validation error or refusal; 3 the registry or the cluster cannot be reached or fails; 4 access denied; 5 not found

### Requirement: Help text carries no tab-indented lines

No line of the long description of any `opm` command SHALL begin with a tab character. Indentation inside help text SHALL be spaces, so a paragraph prints flush left and an example prints at the indentation its author wrote.

#### Scenario: Group help prints flush left

- **WHEN** `opm catalog --help` and `opm registry --help` are run
- **THEN** every paragraph of the description SHALL start in the first column

#### Scenario: The whole command tree

- **WHEN** the long description of every command in the tree is read
- **THEN** no line SHALL begin with a tab character

### Requirement: Force carries out what a command otherwise refuses in order to protect existing state

On every command that offers `--force` without deprecation, the flag SHALL mean one thing: carry out what the command otherwise refuses in order to protect existing state. `opm instance apply` and `opm module apply` SHALL prune every tracked resource on an empty render only with `--force`; `opm platform pull` SHALL replace the contents of a non-empty directory only with `--force`; `opm config init` SHALL overwrite an existing configuration only with `--force`. `--force` SHALL default to false.

#### Scenario: Force keeps its meaning on the commands that refuse

- **WHEN** the flags of `opm instance apply`, `opm module apply`, `opm platform pull` and `opm config init` are read
- **THEN** each SHALL offer `--force`, default false, not deprecated

### Requirement: No command offers a non-deprecated `--force` whose effect is to skip a confirmation prompt

No command SHALL offer a non-deprecated `--force` whose effect is to skip a confirmation prompt.

#### Scenario: Force is not the prompt flag of instance delete

- **WHEN** the help of `opm instance delete` is printed
- **THEN** it SHALL list `--yes` and SHALL NOT list `--force`

### Requirement: `opm version` accepts `-o`/`--output` with exactly the values `text`, `json` and `yaml`

`opm version` SHALL accept `-o`/`--output` with exactly the values `text` (default), `json` and `yaml`. `text` SHALL print what the command printed before the flag existed. `json` and `yaml` SHALL print one object on standard output with the fields `version`, `gitCommit`, `buildDate`, `goVersion` and `cueSDKVersion`.

#### Scenario: Version as JSON

- **WHEN** `opm version -o json` is run
- **THEN** standard output SHALL be one JSON object whose `version` field is the cli version

#### Scenario: Version default is unchanged

- **WHEN** `opm version` is run
- **THEN** standard output SHALL be the text the command printed before `--output` existed

### Requirement: `opm module template list` accepts `-o`/`--output` with exactly the values `table`, `json` and `yaml`

`opm module template list` SHALL accept `-o`/`--output` with exactly the values `table` (default), `json` and `yaml`. `json` and `yaml` SHALL print a list with one object per official template, in the table's order, with the fields `name`, `description` and `defaultMajor`.

#### Scenario: Template list as JSON

- **WHEN** `opm module template list -o json` is run
- **THEN** standard output SHALL be a JSON list with one entry per official template, each with `name`, `description` and `defaultMajor`

### Requirement: Any other `--output` value exits 1 with an invalid output format message and prints nothing on standard output

On both commands any other value SHALL exit 1 with the message `invalid output format "<value>" (valid: <the command's values>)` and print nothing on standard output. (Requirement: `opm version` accepts `-o`/`--output` with exactly the values `text`, `json` and `yaml`) (Requirement: `opm module template list` accepts `-o`/`--output` with exactly the values `table`, `json` and `yaml`)

#### Scenario: Invalid format

- **WHEN** `opm version -o toml` is run
- **THEN** the command SHALL exit 1 and print `invalid output format "toml" (valid: text, json, yaml)`

### Requirement: `--delete-data` is the only flag that deletes tracked PersistentVolumeClaims and it defaults to false

`opm instance delete`, `opm instance apply` and `opm module apply` SHALL each accept `--delete-data`, a boolean flag with default false and no shorthand, and with it SHALL delete tracked PersistentVolumeClaims that they keep without it. No other flag SHALL have that effect: `--yes` only skips the confirmation prompt, and `--force` only allows the prune of an empty render.

#### Scenario: The flag is offered with a safe default

- **WHEN** the flags of `opm instance delete`, `opm instance apply` and `opm module apply` are read
- **THEN** each SHALL offer `--delete-data`, default false, not deprecated, with no shorthand

#### Scenario: Yes alone keeps claims

- **WHEN** `opm instance delete jellyfin -n media --yes` is run for a CLI-owned instance that tracks a PersistentVolumeClaim
- **THEN** the claim SHALL be kept

#### Scenario: Force alone keeps claims

- **WHEN** `opm instance apply --force` prunes every tracked resource of an empty render
- **THEN** a tracked PersistentVolumeClaim SHALL be kept

### Requirement: The help of each command that accepts `--delete-data` says that PersistentVolumeClaims are kept by default

The help of each of the three commands SHALL say that PersistentVolumeClaims are kept by default and SHALL name `--delete-data`. (Requirement: `--delete-data` is the only flag that deletes tracked PersistentVolumeClaims and it defaults to false)

#### Scenario: The help names the flag that deletes claims

- **WHEN** the help of `opm instance delete`, `opm instance apply` or `opm module apply` is printed
- **THEN** it SHALL say that PersistentVolumeClaims are kept by default and SHALL name `--delete-data`
