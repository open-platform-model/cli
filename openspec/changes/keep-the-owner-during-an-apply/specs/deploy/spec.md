## MODIFIED Requirements

### Requirement: An interrupt at any point of an apply is reported

After SIGINT or SIGTERM during an apply of the CLI, the command SHALL record what it applied, unless the instance got another owner in the meantime, SHALL say that it was interrupted and SHALL exit with a failure code, also when the signal comes during the prune, the record write or the wait.

#### Scenario: Signal during the prune

- **WHEN** the signal arrives while stale resources are deleted
- **THEN** the resources not pruned stay recorded and the command says that it was interrupted

#### Scenario: Signal after the last write

- **WHEN** the signal arrives after everything was applied
- **THEN** the command exits with a failure code and says so
