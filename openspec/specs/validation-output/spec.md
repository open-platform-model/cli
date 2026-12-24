# Capability: validation-output

## Purpose

Validation failures from `opm mod vet` and `opm instance vet` reach the user as one grouped block per error class, with `file:line:col` positions attached, instead of one repeated `ERRO` line per underlying CUE error. The e2e suite in `tests/e2e/vet_output_test.go` holds that grouping in place.

## Requirements

### Requirement: E2E Tests for Validation Grouping

The CLI test suite SHALL verify that validation output during module/instance vetting preserves grouped formatting rather than emitting flattened error lines, and SHALL pin the vet verdicts the kernel's values validation produces.

#### Scenario: Vetting an invalid instance

- **WHEN** a user runs `opm instance vet` with conflicting or not-allowed values
- **THEN** the CLI output groups errors by error type and prints associated file line paths cleanly without duplicating `ERRO render failed` for every line.

#### Scenario: Vetting an invalid module directly

- **WHEN** a user runs `opm mod vet` with conflicting or not-allowed values
- **THEN** the CLI output groups errors cleanly without duplicating `ERRO values do not satisfy #config` for every line.

#### Scenario: Open debugValues refused at the schema position

- **WHEN** a user runs `opm mod vet` on a module whose `debugValues` is `_` and whose `#config` has a field without a default
- **THEN** the output SHALL be one grouped block under `values do not satisfy #config` naming the incomplete field at its `#config` position
- **AND** no `not concrete` line SHALL appear
- **AND** the exit code SHALL be 2

#### Scenario: Values files against a module without #config

- **WHEN** a user runs `opm mod vet -f values.cue` on a module that declares no `#config`
- **THEN** the command SHALL refuse with `module does not define #config; values files cannot be validated` and exit 2
- **AND** the output SHALL NOT contain `Values satisfy #config`

### Requirement: A grouped message carries the causes of a wrapped error

The message of a grouped block SHALL hold the message of the error and of every error it wraps, outermost first and separated by `: `. A cause that the message wrapping it already formats into itself SHALL NOT be appended again. Paths and source positions SHALL be shown only with the locations of the block, and the message of an error that wraps nothing SHALL be unchanged.

#### Scenario: A missing embed file

- **WHEN** a module embeds a file that does not exist and the failure prints as a grouped block
- **THEN** the message names `@embed`, the file and the cause `no such file or directory`
- **AND** the block names the position of the `@embed` attribute

#### Scenario: Errors that differ only in their cause

- **WHEN** two errors at the same path have the same own message and different causes
- **THEN** each prints with its own cause, as two issues

#### Scenario: A message that already states its cause

- **WHEN** an error formats the error it wraps into its own message
- **THEN** that cause appears once

### Requirement: A values file that conflicts with values.cue is explained

When an instance command refuses its package because a `-f` file conflicts with a value of the package's `values.cue`, it SHALL add one line that says that values files add and cannot override, and that the value has to be removed from `values.cue` to change it.

#### Scenario: A file overrides a value of the package

- **WHEN** `values.cue` sets `replicas: 3` and a `-f` file sets `replicas: 1`
- **THEN** the conflict prints with the hint
