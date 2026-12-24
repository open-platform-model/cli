## ADDED Requirements

### Requirement: A path identifier whose package is not a valid instance is refused as broken input
A path whose package is not a valid instance (wrong kind, no concrete `metadata.name` or `metadata.namespace`, build failure) SHALL be refused with exit code 2 and an error naming the path, and a path that does not exist SHALL exit 5. (Requirement: Instance cluster-query commands take one instance identifier, detected as a path, a UUID or a name from its shape)

#### Scenario: path that is not a valid instance is refused

- **WHEN** `opm instance status ./jellyfin` is run and the package's `metadata.namespace` is not concrete, or its `kind` is not `ModuleInstance`
- **THEN** the CLI SHALL exit with code 2 and an error naming the path and the refusal

## REMOVED Requirements

### Requirement: A path identifier whose package is not a valid instance is refused with exit code 1

**Reason**: A broken package is broken input, exit 2, in every command.

**Migration**: see the requirement that replaces it and the upgrade note.
