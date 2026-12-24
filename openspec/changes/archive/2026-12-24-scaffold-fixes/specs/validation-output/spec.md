# Spec Delta

## ADDED Requirements

### Requirement: A values file that conflicts with values.cue is explained

When an instance command refuses its package because a `-f` file conflicts with a value of the package's `values.cue`, it SHALL add one line that says that values files add and cannot override, and that the value has to be removed from `values.cue` to change it.

#### Scenario: A file overrides a value of the package

- **WHEN** `values.cue` sets `replicas: 3` and a `-f` file sets `replicas: 1`
- **THEN** the conflict prints with the hint
