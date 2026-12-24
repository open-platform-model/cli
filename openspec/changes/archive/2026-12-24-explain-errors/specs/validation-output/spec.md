## ADDED Requirements

### Requirement: An error of the kernel is printed as findings and never as its text

Every command SHALL print an error of the kernel or of CUE as the findings the library reads from it: a count, then for each the sentence with its field, the user's own file and line (relative to the working directory when close) and at most one place in a module. It SHALL NOT print the text of that error, with `--verbose` or otherwise, because the text can quote a secret.

#### Scenario: A secret in a refused value

- **WHEN** a value of a `core.#Secret` field is refused, in `values.cue` or a CUE, YAML or JSON `-f` file
- **THEN** no output of the command holds it

#### Scenario: An everyday mistake

- **WHEN** a values file gives `replicas: "three"` for an integer
- **THEN** every command prints `values.replicas: got string "three", want int` with that file and line

### Requirement: A finding repeats no unquoted word and points into a module's own file

A finding about a value SHALL NOT repeat a name that CUE read from an unquoted word, which can be a secret. A finding about a name that does not exist in `#config` SHALL name it. A finding about a module's `debugValues` SHALL point at the field in the module's file, and at no file that does not exist.

#### Scenario: A secret without quotes

- **WHEN** a values file or `debugValues` holds a secret without quotes
- **THEN** no output holds it, and the finding says to put text in quotes, or to check the name

#### Scenario: A mistake in the schema

- **WHEN** `#config` holds `replicas: itn & >=1`
- **THEN** `module vet` and `module build` say `reference "itn" not found`

#### Scenario: A refused debug value

- **WHEN** `module vet`, `build` or `apply` refuses a value of `debugValues`
- **THEN** the finding names the line of the field in `module.cue`

### Requirement: A value of controller install is named where it was set

For `opm controller install`, a finding about a value SHALL point at the `-f` file and line that set it, or name the recorded values of the controller instance when they did.

#### Scenario: A file sets the field

- **WHEN** a later `-f` file sets a refused value
- **THEN** the finding names that file and its line

#### Scenario: The record sets the field

- **WHEN** a recorded value is refused
- **THEN** the finding names the recorded values and the command names `--reset-values`

### Requirement: A finding keeps the cause the library reads

A finding SHALL name the cause of a failure that wraps one, such as the file an embed does not find.

#### Scenario: A missing embed file

- **WHEN** a module embeds a file that does not exist
- **THEN** the finding names `@embed`, the file and `no such file or directory`

### Requirement: A values file that conflicts is explained once

When a `-f` file conflicts with a value of the package's `values.cue`, the output SHALL say once that a values file adds and cannot override.

#### Scenario: A file overrides a value of the package

- **WHEN** `values.cue` sets `replicas: 3` and a `-f` file sets `replicas: 1`
- **THEN** the finding says that a values file cannot override, once

## MODIFIED Requirements

### Requirement: E2E Tests for Validation Grouping

The CLI test suite SHALL verify that validation output during module/instance vetting preserves grouped formatting rather than emitting flattened error lines, and SHALL pin the vet verdicts the kernel's values validation produces.

#### Scenario: Vetting an invalid instance

- **WHEN** a user runs `opm instance vet` with conflicting or not-allowed values
- **THEN** the CLI output prints one finding for each problem with its file and line, under one `render failed` line.

#### Scenario: Vetting an invalid module directly

- **WHEN** a user runs `opm mod vet` with conflicting or not-allowed values
- **THEN** the CLI prints one finding for each problem under one `values do not satisfy #config` line.

#### Scenario: Open debugValues refused at the schema position

- **WHEN** a user runs `opm mod vet` on a module whose `debugValues` is `_` and whose `#config` has a field without a default
- **THEN** the output SHALL be one grouped block under `values do not satisfy #config` naming the incomplete field at its `#config` position
- **AND** no `not concrete` line SHALL appear
- **AND** the exit code SHALL be 2

#### Scenario: Values files against a module without #config

- **WHEN** a user runs `opm mod vet -f values.cue` on a module that declares no `#config`
- **THEN** the command SHALL refuse with `module does not define #config; values files cannot be validated` and exit 2
- **AND** the output SHALL NOT contain `Values satisfy #config`

## REMOVED Requirements

### Requirement: A grouped message carries the causes of a wrapped error

**Reason**: Messages are no longer grouped from the text of CUE errors.

**Migration**: see the requirement that replaces it and the upgrade note.

### Requirement: A values file that conflicts with values.cue is explained

**Reason**: The library says it in the finding, so the cli adds no line of its own.

**Migration**: see the requirement that replaces it and the upgrade note.
