## MODIFIED Requirements

### Requirement: pull has no local fallback

With no readable Platform CR the command SHALL fail with the not-found error code, naming the CR; no local platform stands in. A recorded registry that cannot be generated SHALL fail with the generation diagnostic: an unpublished pin as not found, a legacy spec without versions with the validation error code. A cluster that cannot be reached SHALL fail with the connectivity error code, and a read of the Platform that the cluster denies SHALL fail with the permission error code.

#### Scenario: No Platform CR

- **WHEN** the cluster has no Platform named `cluster`
- **THEN** the command exits with the not-found code and the message names the CR and says there is no cluster package to pull
