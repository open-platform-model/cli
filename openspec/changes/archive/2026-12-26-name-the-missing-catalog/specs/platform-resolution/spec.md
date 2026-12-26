## MODIFIED Requirements

### Requirement: The Platform seed takes each catalog major that resolves

The seed of `opm controller install` SHALL resolve catalog 4 and catalog 5 each within its own major, in the selected mode. A major with nothing to select SHALL be left out, and a warning after the create SHALL name it. When no major has a version to select, resolution SHALL refuse for catalog 4. A listing that fails in transport SHALL fail the install.

#### Scenario: A mirror holds only catalog 4

- **WHEN** the registry has releases of catalog 4 and none of catalog 5
- **THEN** install SHALL complete and seed catalog 4
- **AND** a warning SHALL say that catalog 5 is not in the Platform

#### Scenario: No major has a release

- **WHEN** neither major has a release
- **THEN** install SHALL exit 2 naming `--catalog-prerelease`, with nothing applied

#### Scenario: The listing of one major fails

- **WHEN** the listing of one major fails in transport
- **THEN** install SHALL exit 3 with nothing applied

#### Scenario: Prerelease mode is per major

- **WHEN** install runs with `--catalog-prerelease`
- **THEN** each major SHALL resolve to its newest prerelease, and a major with none to its newest release

