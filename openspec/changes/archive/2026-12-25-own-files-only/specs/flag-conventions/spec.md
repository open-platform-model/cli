# Spec Delta

## MODIFIED Requirements

### Requirement: Force carries out what a command otherwise refuses in order to protect existing state

On every command that offers `--force` without deprecation, the flag SHALL mean: carry out what the command otherwise refuses in order to protect existing state. It gates: the prune of every tracked resource on an empty render (`instance apply`, `module apply`), writing into a non-empty directory (`platform pull`, which deletes nothing) and replacing an existing configuration (`config init`). `--force` SHALL default to false.

#### Scenario: Force keeps its meaning on the commands that refuse

- **WHEN** the flags of `opm instance apply`, `opm module apply`, `opm platform pull` and `opm config init` are read
- **THEN** each SHALL offer `--force`, default false, not deprecated
