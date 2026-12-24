## ADDED Requirements

### Requirement: A 403 answer to the already-published lookup is a refused credential

Publish SHALL exit 0 on success, 2 on any refusal, 4 when a registry refuses the caller (a 401 or 403 answer), 3 when a registry operation fails in any other way, 5 for a directory that does not exist, and 1 on unexpected failure. A 403 answer to the already-published lookup SHALL exit 4 before any push, on a dry run too.

#### Scenario: A forbidden lookup is refused

- **WHEN** the registry answers the already-published lookup with 403
- **THEN** the command exits 4, names `opm registry login <host>` and pushes nothing

## MODIFIED Requirements

### Requirement: A refusing token endpoint is a refused credential

A registry that hands out bearer tokens and whose token endpoint refuses the caller SHALL be a refused credential like any other: a 401 from the token endpoint on the lookup or the core-schema fetch, and a 401 or 403 from it on the push. A 403 from the token endpoint on the lookup or the core-schema fetch SHALL exit 4 too.

#### Scenario: A refusing token endpoint is not called unreachable

- **WHEN** the registry hands out bearer tokens and its token endpoint answers 403 to the push
- **THEN** the command exits 4
- **AND** the message says the registry refused the credentials, carries "403 Forbidden" and points to `opm registry login <host>`
- **AND** the message does not contain "unreachable"

## REMOVED Requirements

### Requirement: A 403 answer to the already-published lookup is not a failure

**Reason**: A forbidden listing is a refusal, not an unpublished module.

**Migration**: see the requirement that replaces it and the upgrade note.
