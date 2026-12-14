## MODIFIED Requirements

### Requirement: The exact content `cue mod tidy` produces holds every needed dependency at the version minimum version selection picks and no other

The exact content `cue mod tidy` of the CUE version the CLI embeds produces for the same tree and registry SHALL mean every dependency an import in the module needs, at the version minimum version selection picks; a dependency imported for the first time at its latest published version; no dependency that no import needs; and `default: true` markers where CUE writes them.

#### Scenario: Missing dependency is added

- **WHEN** a module imports `opmodel.dev/core@v1` and its `cue.mod/module.cue` has no `deps` entry for it
- **THEN** `opm module tidy` adds `"opmodel.dev/core@v1"` pinned to the newest version the registry serves, and exits 0

#### Scenario: Unused dependency is removed

- **WHEN** `cue.mod/module.cue` pins a module that no file in the module imports, directly or transitively
- **THEN** `opm module tidy` removes that entry and exits 0
