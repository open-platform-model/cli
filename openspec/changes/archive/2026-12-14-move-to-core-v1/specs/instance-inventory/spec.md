## RENAMED Requirements

- FROM: `### Requirement: The CLI writes the module identity verbatim from core-v2 metadata`
- TO: `### Requirement: The CLI writes the module identity verbatim from core metadata`

## MODIFIED Requirements

### Requirement: The CLI writes the module identity verbatim from core metadata

On apply in CLI-executor mode, the CLI SHALL server-side-apply the CR spec with field manager `opm-cli`, containing: `spec.module.path` and `spec.module.version` set to the module's declared identity **read verbatim from the module's core metadata**: `spec.module.path` is `metadata.modulePath` as-is (the complete major-suffixed registry address; no composition from a parent prefix and a name), and `spec.module.version` is `metadata.version` normalized to the `v`-prefixed registry-tag form.

#### Scenario: No address arithmetic

- **WHEN** the written path is compared to the module's declared `metadata.modulePath`
- **THEN** they SHALL be byte-identical: no major tag, leaf, or prefix is computed by the CLI
