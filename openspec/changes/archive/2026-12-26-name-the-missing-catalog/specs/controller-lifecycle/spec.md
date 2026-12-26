## ADDED Requirements

### Requirement: The warning about a left-out catalog says what must happen first

The warning about a catalog that a created Platform does not have SHALL give the advice of its reason, and never only to add it: for a controller older than 1.5, to upgrade the controller first; for a registry without the catalog, to publish or mirror it first, because a Platform with a catalog that cannot be fetched does not build.

#### Scenario: An older controller

- **WHEN** install deploys a controller older than 1.5 on a cluster with no Platform
- **THEN** the warning says to upgrade the controller first

#### Scenario: A mirror without catalog 5

- **WHEN** the registry has no release of catalog 5
- **THEN** the warning says to publish or mirror it first
