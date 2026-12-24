## MODIFIED Requirements

### Requirement: Tidy resolves through the CLI's registry

Tidy SHALL resolve modules through the registry mapping the CLI resolves for every other command (`--registry` flag, then `OPM_REGISTRY`, then the config file's `registry`). When none of those is set, it SHALL fall back to the process's `CUE_REGISTRY` and then CUE's default, as the `cue` tool would. The registry resolved for one tidy SHALL NOT leak into anything the same process does afterwards.

#### Scenario: Flag routes resolution

- **WHEN** `opm --registry 'testing.opmodel.dev=localhost:5000+insecure,registry.cue.works' module tidy` runs and the process environment sets a different `CUE_REGISTRY`
- **THEN** modules under `testing.opmodel.dev` are fetched from `localhost:5000`

#### Scenario: Unreachable registry

- **WHEN** a dependency must be fetched and the registry that serves it cannot be reached
- **THEN** the command exits 3 with the resolver's error text, and no file is written. A registry that refuses the caller exits 4, and a directory that does not exist exits 5
