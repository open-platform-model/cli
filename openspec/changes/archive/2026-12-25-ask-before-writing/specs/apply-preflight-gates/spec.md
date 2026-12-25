## ADDED Requirements

### Requirement: Every object is asked about before the first write

Before the first write of a real apply, `opm instance apply` and `opm module apply` SHALL send every object as a server-side dry run with the field manager and force of the apply. When the API server refuses one, the command SHALL write nothing, name each refused object with its reason and remedy, and exit 1.

#### Scenario: One object is refused

- **WHEN** the dry run of one of three objects is refused
- **THEN** no object and no record is written

### Requirement: An object that cannot be judged alone does not stop the apply

The apply SHALL go on when the dry run can give no verdict: for a custom resource whose definition the same apply creates or changes, and for an object in a namespace the same apply creates.

#### Scenario: A custom resource comes with its definition

- **WHEN** the apply creates a definition and a resource of it
- **THEN** the resource is not asked about and the apply goes on

#### Scenario: No verdict from the cluster

- **WHEN** the kind is not served, a webhook does not support dry run, the caller may not patch the object, or the answer is no verdict on the object
- **THEN** the apply goes on

### Requirement: A refused selector change names the label

When the API server refuses a change of `spec.selector` and the selector differs from the live one because of the labels, the command SHALL name the added, changed or removed labels.

#### Scenario: A label was added

- **WHEN** the rendered selector holds a label the live one does not
- **THEN** the message names that label

### Requirement: A finished one-time task that changed is replaced

When the dry run of the instance's own finished batch/v1 Job is refused only for fields that cannot change, the apply SHALL delete the Job with its pods, wait until it is gone, create the new one and print a line `replaced`. A Job that has not finished SHALL NOT be touched: the apply SHALL stop before the first write and say that the task still runs and what to do.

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
