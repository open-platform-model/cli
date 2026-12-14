## ADDED Requirements

### Requirement: The templates are built on the core major of the kernel

Each of the three templates SHALL import the core module at the major of the cli's kernel, and SHALL pin the core release that its catalog pins. A change that moves the pins of a template SHALL advance the version of that template.

#### Scenario: Each template pins core 1.2.0 and catalog 4.9.0

- **WHEN** the module files of `templates/minimal`, `templates/standard` and `templates/advanced` are read after the move
- **THEN** each pins `opmodel.dev/core@v1` at `v1.2.0` and `opmodel.dev/catalogs/opm@v4` at `v4.9.0`, each source file imports `opmodel.dev/core@v1`, and each template carries a version that the registry does not hold yet

#### Scenario: A template passes the publish gates on core 1

- **WHEN** `opm module publish templates/<name> --dry-run` runs with the cli of the tree for each of the three templates
- **THEN** every publish gate passes, and nothing is pushed
