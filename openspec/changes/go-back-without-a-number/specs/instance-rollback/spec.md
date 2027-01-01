## ADDED Requirements

### Requirement: Without a number the last healthy version comes back

`opm instance rollback <name>` without a revision SHALL go to the version that `LastHealthy` of the library package `opm/k8s/revisions` chooses. Before the first write it SHALL name that version and each one that it passes over, with the reason: it was never seen healthy, somebody went back from it, or it is the version that runs now.

#### Scenario: A broken version in between

- **WHEN** revisions 1 and 2 were seen healthy, 3 and 4 were not, and 4 runs
- **THEN** the command goes to 2, and the output names 3 as never seen healthy

#### Scenario: Once more

- **WHEN** revisions 1 and 2 were seen healthy, 3 is another healthy version, and the command runs twice
- **THEN** the first run goes to 2 and the second one to 1

#### Scenario: Twelve broken versions

- **WHEN** revision 1 was seen healthy and twelve later ones were not
- **THEN** the command goes to 1

### Requirement: Without a healthy version the command asks for a number

When no version can be chosen, the command SHALL change nothing and exit 2. The message SHALL name the earlier revisions with the reason why each is not taken, and the command with a number.

#### Scenario: None was seen healthy

- **WHEN** revisions 1 to 3 were never seen healthy and no number is given
- **THEN** the command exits 2, names 1 and 2 as never seen healthy, and changes nothing

#### Scenario: Only one version

- **WHEN** the list holds only the version that runs
- **THEN** the command exits 2 and says that there is no earlier version

#### Scenario: With a number

- **WHEN** the same instance gets the number of a version that was never seen healthy
- **THEN** the command goes there

### Requirement: The same command again finishes a way back and goes no further

When the newest revision is a way back that was never seen healthy, the command without a number SHALL apply that revision again and wait for it, and SHALL NOT choose an earlier one. When it is not healthy in time, the message SHALL say that going further back needs a number.

#### Scenario: Interrupted and run again

- **WHEN** a way back from 3 to 2 stopped after its first object and is revision 4, and the command runs again without a number
- **THEN** the version of 2 is applied in full, no revision is added, and the command does not go to 1

#### Scenario: Interrupted while it waits

- **WHEN** the command was interrupted after everything was applied and before the app was healthy, and runs again without a number
- **THEN** it waits for that same revision, and does not go to 1

#### Scenario: Not healthy in time

- **WHEN** a way back to 2 was not healthy in time
- **THEN** the message names a revision as the way to go further back, the command without a number applies the version of 2 again, and the command with the number 1 goes to 1

### Requirement: After an apply of an earlier release that did not finish the newest version can come back

When the last apply did not finish and its version is not in the list, the command without a number SHALL take the newest revision too, when that was seen healthy.

#### Scenario: The earlier release was refused midway

- **WHEN** revision 2 was seen healthy, and release 1.6.0 applied another value that the cluster refused midway
- **THEN** the command goes to 2, and its version is revision 3

### Requirement: A version without its values does not come back

When the revision has `restore` `TooLarge`, the command SHALL change nothing and exit 2. The message SHALL say that the values were too large to keep.

#### Scenario: Too large

- **WHEN** the revision that is asked for, with or without a number, is `TooLarge`
- **THEN** the command exits 2, names the revision and the reason, and changes nothing
