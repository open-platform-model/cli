# Spec Delta

## MODIFIED Requirements

### Requirement: `opm catalog registry check` exits 5 for an unpublished coordinate, 3 for every other registry answer and 1 for a failure that asks no registry

`opm catalog registry check <path@version>` SHALL exit 5 when a configured registry does not hold the named version, a 403 on the tag lookup included, because CUE reports it as not found.
Any other registry answer, or none, while the build is fetched SHALL exit 3, the build never judged.
A failure that asks no registry (a registry mapping that does not parse) exits 1.
With no registry configured, a not-held answer SHALL exit 2 and name the missing registry.

**Source**: enhancement 0011 ("A published catalog can be verified out of band").

#### Scenario: Version not published

- **WHEN** the check names a version the registry does not hold
- **THEN** the check exits 5 and prints no report

#### Scenario: Forbidden tag lookup reads as not published

- **WHEN** the registry answers the tag lookup for the named version with status 403
- **THEN** the check exits 5

#### Scenario: No registry configured

- **WHEN** the check runs with no registry configured and the central registry does not serve the named version
- **THEN** the check exits 2 with the no-registry message
- **AND** the message does not say that the version is not published
