## MODIFIED Requirements

### Requirement: pull has no local fallback

With no readable Platform CR the command SHALL fail with the not-found error code, naming the CR; no local platform stands in. A Platform whose recorded registry cannot be generated (an unpublished pin, a legacy spec without versions) SHALL fail with the validation error code and the generation diagnostic. A cluster that cannot be reached SHALL fail with the connectivity error code, and a read of the Platform that the cluster denies SHALL fail with the permission error code.

#### Scenario: No Platform CR

- **WHEN** the cluster has no Platform named `cluster`
- **THEN** the command exits with the not-found code and the message names the CR and says there is no cluster package to pull
