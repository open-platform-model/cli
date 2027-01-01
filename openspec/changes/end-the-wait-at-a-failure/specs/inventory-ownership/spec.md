# inventory-ownership

## ADDED Requirements

### Requirement: The wait for a controller-owned instance ends at once at a reported failure

With `--wait`, an apply of a controller-owned instance SHALL exit 1 as soon as the instance reports `Healthy=False` with reason `JobFailed` or `ProgressDeadlineExceeded` for the written generation. The error SHALL hold the reason and the message of the condition, which names the objects. Every other reason SHALL keep the wait going. When the apply changed nothing, only a report that answers the request to look again SHALL count.

#### Scenario: A task fails

- **WHEN** the controller reports `Healthy=False` with reason `JobFailed` for the written generation
- **THEN** the command exits 1 at the next look with that reason and the objects

#### Scenario: A failure of the version before

- **WHEN** `Healthy=False` with reason `ProgressDeadlineExceeded` is reported for a generation before the written one
- **THEN** the command goes on waiting

#### Scenario: A controller that does not know the reason

- **WHEN** a Job has failed and the controller reports `NotRolledOut`
- **THEN** the command goes on waiting, and exits 1 with the message of the condition when `--timeout` is over
