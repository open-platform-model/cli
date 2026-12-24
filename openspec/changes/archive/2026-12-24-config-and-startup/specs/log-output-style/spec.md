# Spec Delta

## ADDED Requirements

### Requirement: The terminal is not asked for its colors

The CLI SHALL NOT send a color query to the terminal, so that a terminal that answers nothing delays no command and loses no typed line. The color profile SHALL come from whether the output is a terminal and from the environment.

#### Scenario: A silent terminal

- **WHEN** a command runs on a terminal that answers no query
- **THEN** it starts without a wait and writes no color query
