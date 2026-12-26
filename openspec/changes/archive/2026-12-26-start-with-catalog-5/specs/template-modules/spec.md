## MODIFIED Requirements

### Requirement: The templates are built on the core major of the kernel

Each of the three templates SHALL import the core module at the major of the cli's kernel, and SHALL pin the core release that its catalog pins. A change that moves the pins of a template SHALL advance the version of that template.

#### Scenario: Each template pins core 1.2.0 and catalog 4.9.0

- **WHEN** the module files of `templates/minimal`, `templates/standard` and `templates/advanced` are read
- **THEN** each pins core of major 1 and catalog 5, and no catalog 4, and each source file imports `opmodel.dev/core@v1`

#### Scenario: A template passes the publish gates on core 1

- **WHEN** `opm module publish templates/<name> --dry-run` runs with the cli of the tree for each of the three templates
- **THEN** every publish gate passes, and nothing is pushed

## ADDED Requirements

### Requirement: The templates on catalog 5 are a new module major

The official templates SHALL be published at module major 2, and the official table SHALL name that major as the default. A cli resolves the highest release of the major it names, so a release at major 1 would reach clis whose clusters have no catalog 5.

#### Scenario: A bare template name resolves major 2

- **WHEN** `opm module init` runs with a bare official template name
- **THEN** it SHALL resolve the newest release of major 2 of that template

#### Scenario: Major 1 stays available

- **WHEN** `opm module init` runs with `standard@v1`
- **THEN** it SHALL resolve the newest release of major 1
