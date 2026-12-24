## ADDED Requirements

### Requirement: A 403 answer to the already-published lookup is a warning

When the registry refuses (403) to list the versions of the path, publish SHALL warn that it could not check whether the version exists and SHALL go on: the push gives the real answer. A dry run SHALL exit 0.

#### Scenario: A first publish

- **WHEN** the registry answers the lookup with 403 and accepts the push
- **THEN** publish warns, pushes and exits 0

#### Scenario: A dry run

- **WHEN** the registry answers the lookup with 403
- **THEN** the dry run warns and exits 0

## MODIFIED Requirements

### Requirement: A refusing token endpoint is a refused credential

A registry that hands out bearer tokens and whose token endpoint refuses the caller SHALL be a refused credential like any other: a 401 from the token endpoint on the lookup or the core-schema fetch, and a 401 or 403 from it on the push. A 403 from the token endpoint on the core-schema fetch SHALL exit 4 too, and one on the lookup is treated as any 403 answer to the lookup.

#### Scenario: A refusing token endpoint is not called unreachable

- **WHEN** the registry hands out bearer tokens and its token endpoint answers 403 to the push
- **THEN** the command exits 4
- **AND** the message says the registry refused the credentials, carries "403 Forbidden" and points to `opm registry login <host>`
- **AND** the message does not contain "unreachable"

## REMOVED Requirements

### Requirement: A 403 answer to the already-published lookup is a refused credential

**Reason**: Some registries answer 403 for a path that was never published, so a refusal here would block a first publish.

**Migration**: see the requirement that replaces it and the upgrade note.
