# Spec Delta

## ADDED Requirements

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
