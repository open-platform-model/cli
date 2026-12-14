## REMOVED Requirements

### Requirement: A platform whose inventory cannot be read fails naming the missing field and the core release

**Reason**: Its second scenario needs a core release that derives the contract inventory without its `comparable` report. Core major 1 has no such release: 1.2.0 is the first one that derives the inventory, and it derives every report.
**Migration**: The requirement "A platform on an older core fails naming the missing field, the core release, the platform directory and the re-pin command" holds the rule for every field. Library proves the refusal for each single field.

### Requirement: A platform module that pins an older core also names the platform directory and the cue mod get command

**Reason**: Its scenario needs a core release that derives the inventory and its `comparable` report without `providedBy`. Core major 1 has no such release.
**Migration**: The requirement "A platform on an older core fails naming the missing field, the core release, the platform directory and the re-pin command" holds the rule, with a scenario on core `1.1.0`.

## ADDED Requirements

### Requirement: A platform on an older core fails naming the missing field, the core release, the platform directory and the re-pin command

If the platform module pins a core release older than the first one that derives a field the kernel reads, `opm platform check` SHALL fail as a validation failure. The error SHALL name the missing field, the core release that first derives it, the platform directory, and the `cue mod get` command that re-pins core there to the release the kernel was verified against. The command SHALL print no partial report and SHALL give no missing field a default.

#### Scenario: A platform on core 1.1.0 is refused with the re-pin command

- **WHEN** the resolved platform pins `opmodel.dev/core@v1` at `v1.1.0`, which derives no contract inventory
- **THEN** the command fails with the validation error code, naming `#contracts`, the core release `1.2.0`, the platform directory, and `cue mod get opmodel.dev/core@<version>` with the release the kernel was verified against as the command to run in it, and prints no report
