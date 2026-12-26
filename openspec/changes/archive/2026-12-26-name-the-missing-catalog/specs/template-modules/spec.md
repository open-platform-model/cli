## ADDED Requirements

### Requirement: Init names catalog 5

When the scaffold depends on catalog 5, `opm module init` SHALL say in one line that the module uses it and that the Platform of the cluster must have it.

#### Scenario: A scaffold of an official template

- **WHEN** `opm module init` scaffolds a template of major 2
- **THEN** the output names `opmodel.dev/catalogs/opm@v5`
