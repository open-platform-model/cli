## ADDED Requirements

### Requirement: `opm catalog registry check` exits 5 for an unpublished coordinate and by its cause for every other failed read

`opm catalog registry check <path@version>` SHALL exit 5 when a configured registry does not hold the named version. A registry that refuses the caller (401 or 403) SHALL exit 4. Any other registry answer, or none, while the build is fetched SHALL exit 3, the build never judged. A failure that asks no registry (a registry mapping that does not parse) exits 1. With no registry configured, a not-held answer SHALL exit 2 and name the missing registry.

**Source**: enhancement 0011 ("A published catalog can be verified out of band").

#### Scenario: Version not published

- **WHEN** the check names a version the registry does not hold
- **THEN** the check exits 5 and prints no report

#### Scenario: Forbidden read

- **WHEN** the registry answers the lookup of the named version with status 403 and refuses to list the module
- **THEN** the check exits 4 and names `opm registry login <host>`

#### Scenario: No registry configured

- **WHEN** the check runs with no registry configured and the central registry does not serve the named version
- **THEN** the check exits 2 with the no-registry message

## MODIFIED Requirements

### Requirement: `opm catalog registry check` takes the not-held decision from the library's typed fetch classification and never from the message text

`opm catalog registry check <path@version>` SHALL exit 5 when the registry answers that it does not hold the named version and does not refuse to list the module.
The CLI SHALL take the not-held decision from the library's typed fetch classification and SHALL NOT match the registry error's message text itself.

**Source**: enhancement 0011 ("A published catalog can be verified out of band").

**Source**: enhancement 0021 ("A beta line reaches GA only when its exit criteria hold").

#### Scenario: The not-held decision comes from the typed fetch classification

- **WHEN** the check decides whether the registry holds the named version
- **THEN** the CLI SHALL take the not-held decision from the library's typed fetch classification and SHALL NOT match the registry error's message text itself

## REMOVED Requirements

### Requirement: `opm catalog registry check` exits 5 for an unpublished coordinate, 3 for every other registry answer and 1 for a failure that asks no registry

**Reason**: A broken or refused read is judged like in every other command.

**Migration**: see the requirement that replaces it and the upgrade note.
