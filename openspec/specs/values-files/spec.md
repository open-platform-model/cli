# Capability: values-files

## Purpose

Which files the `-f/--values` flag of every command takes, what they mean, and how long the CLI waits for a registry that its own clients ask.

## Requirements

### Requirement: Values files are CUE, JSON or YAML
Every `-f/--values` flag SHALL take files in CUE (`.cue`), JSON (`.json`) and YAML (`.yaml`, `.yml`), read through the library, and a run MAY mix the formats. A top-level `values` field SHALL be the payload; without one the whole file is. A JSON or YAML file is data: it has no imports, references or constraints. A file that cannot be applied in full SHALL be refused with its name before anything is written.

#### Scenario: A YAML file sets a value

- **WHEN** `opm instance build shop -f prod.yaml` runs, the file sets `values.replicas` to 5, and the instance package leaves `replicas` open
- **THEN** the rendered Deployment has 5 replicas

#### Scenario: A YAML file and values.cue state different values

- **WHEN** the package's `values.cue` sets `replicas: 1` and `-f prod.yaml` sets 5
- **THEN** the command exits 2 and names `values.replicas`, `prod.yaml` with its line, and `values.cue` with its line

#### Scenario: A field beside values in a YAML file

- **WHEN** a YAML file holds `values` and `replica` at its top level
- **THEN** the command exits 2 and names the file, the line and `replica`

### Requirement: An unused field beside values in a CUE values file is a warning
When a CUE values file holds a top-level `values` field and a regular field beside it that nothing in the file refers to, a command that renders with the file SHALL warn with the file and the field, and SHALL go on.

#### Scenario: A misplaced field

- **WHEN** `prod.cue` holds `values: replicas: 3` and `replica: 4`
- **THEN** the command warns that `replica` in `prod.cue` has no effect

#### Scenario: A helper field

- **WHEN** `prod.cue` holds `tag: "1.0"` and `values: image: tag: tag`
- **THEN** the command does not warn

### Requirement: The CLI's own registry clients stop waiting for a silent registry
Every registry client that the CLI builds itself SHALL use the library's registry transport, so a registry that accepts the connection and never answers fails within its limits, names the host and exits 3.

#### Scenario: A silent registry

- **WHEN** `opm module build example.com/a/modules/web` runs and the registry of `example.com` never answers
- **THEN** the command exits 3 after one minute and names the registry host
