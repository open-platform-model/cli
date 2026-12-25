## ADDED Requirements

### Requirement: A panic ends in one sentence

When a command panics, the CLI SHALL print one sentence and exit 1. It SHALL print the trace only with `--verbose`.

#### Scenario: The evaluator panics

- **WHEN** a command panics without `--verbose`
- **THEN** no trace is printed and the exit code is 1
