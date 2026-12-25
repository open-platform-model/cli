## ADDED Requirements

### Requirement: A check without an answer stops the apply

When a dry run before the first write gets no response, a server error of an app that brings no webhook, too many requests or credentials that are not accepted, `opm instance apply` and `opm module apply` SHALL write and remove nothing, say to try again, and exit with the code of the cause.

#### Scenario: A failing admission webhook

- **WHEN** the dry run of one object answers with a server error
- **THEN** nothing is written, no Job is deleted and the command exits non-zero

### Requirement: A Job is replaced only when the new one can follow

Before it deletes a finished Job, the apply SHALL ask the API server by a dry run under another name whether it would create the new one, and SHALL keep the old Job when the server refuses or gives no answer. It SHALL delete the old Job in its own turn, directly before it creates the new one. A Job that the server stored although the answer was lost SHALL be recorded as applied.

#### Scenario: A policy that refuses the new task

- **WHEN** the server would not create the new Job
- **THEN** the old Job stays and nothing is written
