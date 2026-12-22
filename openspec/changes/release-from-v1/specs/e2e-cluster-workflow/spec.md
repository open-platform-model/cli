## MODIFIED Requirements

### Requirement: The job always reports a result

The workflow SHALL NOT use a workflow-level path or branch filter beyond the base branches `main` and `v1`, and the job SHALL NOT be skipped through a job-level condition. When the job does not apply, it SHALL finish successfully within its first steps and SHALL print which conditions it checked and that none held. This keeps the check reporting on every pull request, so it can be made a required status check without leaving unrelated pull requests pending.

#### Scenario: Not applicable passes quickly

- **WHEN** the job does not apply
- **THEN** it exits zero without installing kind, and its log names the head branch, the labels and the reason it did not apply

#### Scenario: Required check never pending

- **WHEN** the check is required by a ruleset and a pull request touches none of the listed paths
- **THEN** the check reports success for that pull request's head commit

## ADDED Requirements

### Requirement: The workflow runs one job named `E2E (kind, embedded operator)` on pull requests targeting `main` or `v1` and on `workflow_dispatch`

The workflow SHALL run one job, named `E2E (kind, embedded operator)` (a name the `main` ruleset requires as a status check, kept although nothing is embedded), triggered by `pull_request` targeting `main` or `v1` with the activity types `opened`, `synchronize`, `reopened`, `labeled` and `unlabeled`, and by `workflow_dispatch`.

#### Scenario: The job is named and triggered as the ruleset requires

- **WHEN** a pull request targeting `main` or `v1` is opened, synchronized, reopened, labeled or unlabeled, or the workflow is started by `workflow_dispatch`
- **THEN** the workflow runs one job, named `E2E (kind, embedded operator)`

## REMOVED Requirements

### Requirement: The workflow runs one job named `E2E (kind, embedded operator)` on pull requests targeting `main` and on `workflow_dispatch`
**Reason**: Pull requests into `v1` need the required check.
**Migration**: "The workflow runs one job named `E2E (kind, embedded operator)` on pull requests targeting `main` or `v1` and on `workflow_dispatch`".
