## REMOVED Requirements

### Requirement: Instance metadata and labels are derived by CUE evaluation

**Reason**: Its scenario "Core v2 schema loaded" names core major 2 as the loaded schema and core major 1 as the wrong one. After the move the kernel loads core major 1.
**Migration**: The requirement "Instance metadata and labels are derived by CUE evaluation of the core that library names" holds the same rules, with the core major that library names.

## ADDED Requirements

### Requirement: Instance metadata and labels are derived by CUE evaluation of the core that library names

The builder SHALL load `#ModuleInstance` from the core module that library names as its default schema, `opmodel.dev/core@v1`, resolved from the module's own dependency cache, and inject the module, instance name, namespace, and values via `FillPath`. UUID, labels, and derived metadata fields SHALL be computed by CUE evaluation, not by Go code.

#### Scenario: UUID is deterministic

- **WHEN** the same module, instance name, and namespace are provided
- **THEN** the resulting `ModuleInstance.Metadata.UUID` SHALL be identical across builds

#### Scenario: Labels are populated from CUE evaluation

- **WHEN** the instance is built successfully
- **THEN** `ModuleInstance.Metadata.Labels` SHALL contain all expected OPM labels as evaluated by `#ModuleInstance`

#### Scenario: The core schema is on the major that library names

- **WHEN** the builder loads the core schema
- **THEN** it SHALL load `opmodel.dev/core@v1`
- **AND** a module with no `opmodel.dev/core@v1` in its dependency list SHALL fail at the import of core, and no object SHALL be rendered
