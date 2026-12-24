## ADDED Requirements

### Requirement: A refused registry is said to have refused

A registry that answers 401 or 403 SHALL give exit 4 with the `opm registry login` command and the registry's answer. A 403 that is a rate limit SHALL exit 3 and say to try again later. Before it says that nothing is published, a command SHALL list once more; after a failed load it SHALL ask only about modules that the error names, and keep that error in the message.

#### Scenario: Listing refused

- **WHEN** the registry answers 403 and a command looks a module up
- **THEN** it exits 4, names the path and `opm registry login <host>`, and does not say that nothing is published

#### Scenario: Another module is refused

- **WHEN** a load fails on a broken import while an unrelated dependency is refused
- **THEN** the command reports the broken import with its file and line, exit 2

#### Scenario: Rate limit

- **WHEN** the registry answers 403 with a rate limit
- **THEN** the command exits 3, shows the answer and says to try again later

## REMOVED Requirements

### Requirement: A refused registry is not reported as an empty one

**Reason**: A rate limit is no refusal, and only modules the failure names are asked about.

**Migration**: see the requirement that replaces it and the upgrade note.
