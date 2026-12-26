## MODIFIED Requirements

### Requirement: Install seeds the cluster Platform after the controller rolls out

After the controller's rollout, and unless `--skip-platform` or `--crds-only` is given, install SHALL create the singleton `cluster` Platform subscribing to the catalog builds it resolved before contacting the cluster, one for catalog 4 and one for catalog 5, with a plain create as field manager `opm-cli`, never server-side apply or update. Source: enhancement 0006 (the CLI writes an un-owned `cluster` Platform).

#### Scenario: Platform is seeded on a full install

- **WHEN** install completes against a cluster with no `Platform` CR
- **THEN** a `Platform` named `cluster` exists, subscribing to the resolved build of each catalog major, and the output names each catalog module path and version

#### Scenario: A controller older than 1.5 gets no catalog 5

- **WHEN** install deploys a controller older than 1.5 on a cluster with no `Platform` CR
- **THEN** the `Platform` subscribes to catalog 4 only
- **AND** a warning names catalog 5 and the controller version it needs
