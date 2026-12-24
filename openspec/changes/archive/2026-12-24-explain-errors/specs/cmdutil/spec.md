## ADDED Requirements

### Requirement: PrintValidationError prints the findings of a kernel error

For an error of the kernel or of CUE, `PrintValidationError` SHALL print the header with the number of findings, then the findings. A `ValidationError` with details keeps its own form. For other errors it SHALL use the key-value log format.

#### Scenario: Kernel validation error

- **WHEN** it is called with the error of the kernel's values validation
- **THEN** it prints the count and one finding per problem with the values file position

#### Scenario: Generic error

- **WHEN** it is called with a plain `error`
- **THEN** it uses the standard error log format

### Requirement: An unresolved demand is a finding

A refused demand SHALL print as the library's finding for its component, which names the contract and what the platform has instead.

#### Scenario: Alternatives exist

- **WHEN** the platform implements the contract at another version
- **THEN** the finding names the component, the contract and that version

## REMOVED Requirements

### Requirement: PrintValidationError groups CUE positions on any error

**Reason**: The findings replace the grouped CUE details.

**Migration**: see the requirement that replaces it and the upgrade note.

### Requirement: Unresolved demands are rendered from the demand rows and name the defining catalog

**Reason**: The library words an unresolved demand.

**Migration**: see the requirement that replaces it and the upgrade note.
