## ADDED Requirements

### Requirement: A repair that creates cue.mod writes its dependencies

When repair creates `cue.mod/module.cue`, it SHALL then write the dependencies that the module imports. When the registry cannot answer, the repair SHALL stay and the command SHALL name `opm module tidy` as the step that finishes it.

#### Scenario: Repaired module loads

- **WHEN** `opm module init --yes` repairs a module without `cue.mod` that imports a dependency
- **THEN** the written `cue.mod/module.cue` states that dependency
