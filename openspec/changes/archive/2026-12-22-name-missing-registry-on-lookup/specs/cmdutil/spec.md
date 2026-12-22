# Spec Delta

## ADDED Requirements

### Requirement: A lookup with no registry configured names the missing registry

When no registry is configured (no `--registry`, no `OPM_REGISTRY`, no `registry` in the config file and no `CUE_REGISTRY`) and a lookup of a module, catalog or template is answered with no version of it at all, the command SHALL exit 2 with a message that says no registry is configured, names what was looked up, and points to `opm config init` and `OPM_REGISTRY`. It SHALL NOT say that the artifact has no published version. With a registry configured the refusal of the lookup SHALL be unchanged.

#### Scenario: Install with no registry configured

- **WHEN** `opm controller install` runs with no registry configured, with or without `--catalog-prerelease` or `--skip-platform`
- **THEN** the command exits 2 with the no-registry message before any cluster call
- **AND** the message does not say that the catalog or the module has no published release

#### Scenario: A module or template lookup with no registry configured

- **WHEN** `opm module build` of a published module, `opm instance init` or `opm module init` runs with no registry configured
- **THEN** the command exits 2 with the no-registry message

#### Scenario: A registry is configured

- **WHEN** a configured registry holds no version of the looked-up path
- **THEN** the command refuses as before and does not say that no registry is configured
