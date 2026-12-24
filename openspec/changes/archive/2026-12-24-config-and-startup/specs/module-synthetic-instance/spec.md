# Spec Delta

## ADDED Requirements

### Requirement: module build, vet and apply take the configured namespace

For `opm module build`, `opm module vet` and `opm module apply` the synthetic `metadata.namespace` SHALL be the value of `--namespace`, else of `OPM_NAMESPACE`, else `kubernetes.namespace` of the config file, else `"default"`.

#### Scenario: The config file names a namespace

- **WHEN** neither the flag nor the environment names one and the config file sets `kubernetes.namespace`
- **THEN** `module build` renders into that namespace

### Requirement: The configured namespace does not install a second copy

When the namespace of `opm module apply` comes from the config file and is not `default`, the instance is not found recorded in that namespace (a failed read counts as not found) and an instance of the same name is recorded in `default`, apply SHALL exit 2 before any write and name both `-n default` and `-n <configured namespace>`. When reading `default` is forbidden, apply SHALL say so in one line and go on.

#### Scenario: The app runs in default

- **WHEN** the config file names `team` and the instance is recorded in `default` only
- **THEN** apply exits 2 and writes nothing

## MODIFIED Requirements

### Requirement: Synthetic instance metadata defaults

The synthesis SHALL produce a `metadata.name` and `metadata.namespace` for the synthetic `#ModuleInstance` even when the user has not supplied them. The default name SHALL be a valid instance name for every valid module name: a module name is a CUE package name, which may carry `_` but never `-`, while an instance name is a DNS label, which may carry `-` but never `_`.

#### Scenario: Default name derived from module metadata

- **WHEN** the user does not pass `--name`
- **THEN** the synthetic `metadata.name` SHALL be `"<module.metadata.name>-debug"` with every `_` in the module name replaced by `-`

#### Scenario: Multi-word module name

- **WHEN** a module named `my_app` is synthesized without `--name`
- **THEN** the synthetic `metadata.name` SHALL be `"my-app-debug"`
- **AND** synthesis SHALL NOT refuse the name

#### Scenario: Default namespace

- **WHEN** the user does not pass `--namespace`
- **THEN** the synthetic `metadata.namespace` SHALL be `"default"`, unless `OPM_NAMESPACE` or the config file names another

#### Scenario: Flag overrides

- **WHEN** the user passes `--name <n>` or `--namespace <ns>` (or both)
- **THEN** the synthetic `metadata.name` and/or `metadata.namespace` SHALL take the flag values
