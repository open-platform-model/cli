## ADDED Requirements

### Requirement: The cluster check judges what the Platform asks for

Without a directory, `opm platform check` SHALL check the subscriptions of `spec.registry` and the catalog of each active registration. When the controller reports the present generation as not Ready, the command SHALL print its reason and message, name the package identity renders still use, and exit 2.

#### Scenario: A refused Platform

- **WHEN** the controller refused the Platform and the last good package is older
- **THEN** the command exits 2 with the reason of the controller
