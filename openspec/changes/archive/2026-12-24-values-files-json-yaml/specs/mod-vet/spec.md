## MODIFIED Requirements

### Requirement: mod vet accepts values files for validation

The `opm mod vet` command SHALL support `--values` / `-f` flags for providing external values files (in the formats of the `values-files` capability), matching the behavior of `mod build`.

#### Scenario: Validate with external values

- **WHEN** `opm mod vet . -f prod-values.cue` is run
- **THEN** the command SHALL validate `prod-values.cue` against the module's `#config`
- **THEN** validation SHALL use the merged values
