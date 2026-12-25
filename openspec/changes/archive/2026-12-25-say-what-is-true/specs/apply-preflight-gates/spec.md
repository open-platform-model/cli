## ADDED Requirements

### Requirement: A missing service account is named

`opm instance apply` and `opm module apply` SHALL warn once for each service account that a rendered pod asks for, that is not `default`, is not rendered and is not in the namespace. The warning SHALL NOT fail the command. When the account cannot be read, there SHALL be no warning.

#### Scenario: An account nothing creates

- **WHEN** a workload names a service account that neither the module nor the cluster holds
- **THEN** the apply warns and goes on
