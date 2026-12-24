## MODIFIED Requirements

### Requirement: Unit tests run on every push
The CI workflow SHALL run `go test ./internal/...` on the Go version `go.mod` names on every push to any branch.

#### Scenario: Unit tests pass
- **WHEN** a push is made to any branch
- **THEN** the unit test job runs and exits zero if all tests pass

#### Scenario: Unit tests fail
- **WHEN** a push introduces a failing unit test
- **THEN** the unit job exits non-zero and the commit is marked failed

### Requirement: The linter configuration is verified without the network
Every `Lint` job that runs golangci-lint (in `.github/workflows/ci.yml` and `.github/workflows/pr.yml`) SHALL verify `.golangci.yml` against the JSON schema built into the installed golangci-lint, and SHALL NOT download a schema at run time. The golangci-lint action's own configuration check, which downloads the schema, SHALL be off. The verification SHALL give the same result when no network is reachable, and `task lint` SHALL run the same verification before the linters.

#### Scenario: A valid configuration passes with the linter's website unreachable
- **WHEN** the configuration check runs for a valid `.golangci.yml` and `golangci-lint.run` cannot be reached
- **THEN** the check exits zero

#### Scenario: An invalid configuration fails the job
- **WHEN** `.golangci.yml` holds a key the schema does not allow
- **THEN** the configuration check exits non-zero and prints the schema violation

#### Scenario: The action's own check is refused
- **WHEN** a workflow step uses the golangci-lint action without turning its configuration check off
- **THEN** the configuration check exits non-zero and names the workflow

### Requirement: The configuration check fails when the linter version rules do not hold or the installed golangci-lint is of another minor line

The configuration check SHALL fail when any of these does not hold, and when the installed golangci-lint is of another minor line than the file names.
(Requirements: One file names the linter version CI installs; Every use of the golangci-lint action reads that file and pins one action commit)

#### Scenario: The installed linter is of another minor line
- **WHEN** the golangci-lint on `PATH` reports a minor line other than the one `.golangci-lint-version` names
- **THEN** the configuration check exits non-zero and prints both versions

## REMOVED Requirements

### Requirement: The committed golangci-lint schema matches the linter version's minor line and its checksum

**Reason**: golangci-lint v2.14.0 has no flag that takes a schema file; it verifies against its embedded schema.

**Migration**: Edit only `.golangci-lint-version` to move the linter.
