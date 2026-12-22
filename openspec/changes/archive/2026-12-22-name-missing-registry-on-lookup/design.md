## Context

`cmdutil.NoRegistryError` already names a missing registry when the core schema cannot be loaded (publish and vet). The lookups never asked it.

## Research & Decisions

### Where the empty registry becomes "no published versions"
**Context**: the listing succeeds and is empty, so no error reaches the existing check.
**Explored**: every caller of a version listing: catalog resolution, published module resolution, template resolution, and the fetch of `catalog registry check`.
**Options considered**:
1. Refuse before the lookup when no registry is configured. A run that a warm CUE cache or the central registry can serve would fail.
2. After the lookup, when it was answered with nothing, ask the shared check.
**Decision**: option 2.
**Rationale**: it keeps the rule the shared check already states: ask only after the operation failed.

## Goals / Non-Goals

**Goals:** name the missing registry wherever an empty answer was reported as an unpublished artifact.

**Non-Goals:** a lookup that gets no answer at all keeps its connectivity error and exit 3. The dependency errors of `tidy` stay as they are.

## Approach

- `publish.Refusal` gains `Unserved`, the module path for which the listing held no version at all.
- `cmdutil.UnservedError(cfg, err)` turns such a refusal into the no-registry error, and returns nil when a registry is configured (`--registry`, `OPM_REGISTRY`, the config file or `CUE_REGISTRY`).
- `catalog registry check` asks the same check for a build that is not held.

A listing that holds versions, none of them selectable, keeps its refusal: a registry that serves the module answered it.
