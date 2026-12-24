# Spec Delta

## MODIFIED Requirements

### Requirement: Tree discovers resources via inventory

The `opm instance tree` command SHALL discover deployed resources by looking up the instance's ModuleInstance record (via `query.ResolveInventory` / `inventory.DiscoverResourcesFromInventory`), then fetching each tracked resource by GVK + name. It MUST NOT require module source or re-rendering. The instance is identified by the positional `<file|name|uuid>` argument defined in the `inst-commands` capability.

#### Scenario: Tree shows deployed resources by instance name

- **WHEN** the user runs `opm instance tree jellyfin -n media`
- **THEN** the command SHALL look up the ModuleInstance record for instance name `jellyfin` in namespace `media` and display all tracked resources

#### Scenario: Tree shows deployed resources by instance UUID

- **WHEN** the user runs `opm instance tree abc123-def456 -n media`
- **THEN** the command SHALL resolve the argument as an instance UUID, look up its ModuleInstance record in namespace `media`, and display all tracked resources

#### Scenario: No resources found

- **WHEN** no ModuleInstance record is found for the given instance and namespace, or none of its tracked resources is live
- **THEN** the command SHALL exit with code 5 and report `instance "<name>" not found in namespace "<namespace>"`, or `no resources found` when the record tracks resources and none is live

#### Scenario: The record tracks nothing

- **WHEN** the record tracks no resource
- **THEN** the command SHALL print an empty tree and exit 0
