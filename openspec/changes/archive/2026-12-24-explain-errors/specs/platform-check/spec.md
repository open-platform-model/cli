## ADDED Requirements

### Requirement: A platform that does not build fails with its findings and the validation error code

If the resolved platform does not build, `opm platform check` SHALL print the findings of the failure and exit with the validation error code, rather than reporting an empty inventory.

#### Scenario: A broken platform module reports the build error

- **WHEN** the platform module's registry entry names a catalog it cannot resolve
- **THEN** the command prints the findings, exits non-zero and prints no contract report

## REMOVED Requirements

### Requirement: A platform that does not build fails with the grouped CUE diagnostics and the validation error code

**Reason**: The findings replace the grouped diagnostics.

**Migration**: see the requirement that replaces it and the upgrade note.
