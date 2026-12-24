# Spec Delta

## ADDED Requirements

### Requirement: Events include the instance's own events

`opm instance events` SHALL also list the events of the `ModuleInstance` itself. An instance with a record and no tracked resource SHALL NOT be reported as not found.

#### Scenario: Instance that never applied

- **WHEN** an instance tracks no resource and its `ModuleInstance` has a `Warning` event
- **THEN** the event SHALL be listed and the command SHALL exit 0
