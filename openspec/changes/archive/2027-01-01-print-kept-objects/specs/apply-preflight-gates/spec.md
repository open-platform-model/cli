## MODIFIED Requirements

### Requirement: A finished one-time task that changed is replaced

When the dry run of the instance's own finished batch/v1 Job is refused only for fields that cannot change, the apply SHALL delete the Job with its pods, wait until it is gone, create the new one and print a line `replaced`. A Job that has not finished SHALL NOT be touched: the apply SHALL stop before the first write and say that the task still runs and what to do. The mark `opmodel.dev/keep` SHALL NOT stop the replacement of a finished Job.

#### Scenario: Finished task

- **WHEN** a Job of the instance with the condition Complete or Failed changed its pod template, and it carries no adopt annotation
- **THEN** it is deleted with a UID and resourceVersion precondition and created again, and the command says so

#### Scenario: Dry run

- **WHEN** `--dry-run` or `instance diff` meets such a task
- **THEN** it says `would replace`

#### Scenario: Running task

- **WHEN** the changed Job has no Complete or Failed condition
- **THEN** nothing is deleted or written, and the command says that the task still runs

#### Scenario: Unchanged task

- **WHEN** the API server accepts the dry run of a Job
- **THEN** the Job is not replaced

#### Scenario: Marked finished task

- **WHEN** a finished Job of the instance that is marked changed its pod template
- **THEN** it is replaced, as an unmarked one
