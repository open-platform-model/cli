# mod-apply

## MODIFIED Requirements

### Requirement: `opm module apply` accepts the flag `--wait`

The `module apply` subcommand SHALL accept the following flags with the listed behavior:

| Flag | Type | Default | Behavior |
| --- | --- | --- | --- |
| `--wait` | bool | false | After a successful apply and inventory write, block until every applied resource is healthy; for a controller-managed instance, until the controller reports the instance healthy; ignored on `--dry-run` |

#### Scenario: Wait blocks until the applied resources are healthy

- **WHEN** the user runs `opm module apply ./my-module --wait` against a CLI-managed instance
- **THEN** after the apply and inventory write the subcommand SHALL poll every applied resource until each is healthy per the library's `health.IsHealthy(health.Evaluate(...))` from `opm/k8s/health`
- **AND** SHALL print a success line and exit 0 once all are healthy
- **WHEN** `--timeout` elapses first, or an applied resource has disappeared
- **THEN** the subcommand SHALL exit non-zero with an error that lists the resources not yet healthy
- **AND** the applied resources and the inventory SHALL be left in place

#### Scenario: Wait is skipped on dry-run

- **WHEN** the user runs `opm module apply ./my-module --wait --dry-run`
- **THEN** the subcommand SHALL NOT poll the cluster for readiness

### Requirement: `opm module apply` accepts the flag `--timeout`

The `module apply` subcommand SHALL accept the following flags with the listed behavior:

| Flag | Type | Default | Behavior |
| --- | --- | --- | --- |
| `--timeout` | duration | 5m | Bound on the CustomResourceDefinition establish wait, counted from the start of the apply; on the `--wait` readiness wait, which gets a full `--timeout` of its own; and, for a controller-managed instance, on the wait for the controller, which covers the reconcile and, with `--wait`, the health together |

#### Scenario: The timeout bounds the readiness wait

- **WHEN** the user runs `opm module apply ./my-module --wait` against a CLI-managed instance
- **THEN** after the apply and inventory write the subcommand SHALL poll every applied resource until each is healthy per the library's `health.IsHealthy(health.Evaluate(...))` from `opm/k8s/health`
- **AND** SHALL print a success line and exit 0 once all are healthy
- **WHEN** `--timeout` elapses first, or an applied resource has disappeared
- **THEN** the subcommand SHALL exit non-zero with an error that lists the resources not yet healthy
- **AND** the applied resources and the inventory SHALL be left in place
