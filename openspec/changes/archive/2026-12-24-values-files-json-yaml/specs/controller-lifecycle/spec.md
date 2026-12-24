## MODIFIED Requirements

### Requirement: Install layers values over the values recorded on the controller instance

Install SHALL take values for the controller module from `-f/--values` files, layered in order over the values recorded on the controller's instance: maps merge, and a scalar or list given in a later source replaces the earlier one. `--reset-values` SHALL drop the recorded values for that run. The module's `debugValues` SHALL NOT be used. Source: enhancement 0006 ("`spec.values` is the sole authoritative render input; the CLI unifies all value inputs into it; resolves OQ10").

#### Scenario: Changing one value keeps the others

- **WHEN** the record holds a registry mapping and a replica count, and install runs with a file setting only the replica count
- **THEN** the render carries the new replica count and the recorded registry mapping

#### Scenario: A values file with no known extension is CUE

- **WHEN** `opm controller install -f <(echo 'values: replicas: 2')` runs
- **THEN** the file is read as CUE and the render carries 2 replicas
