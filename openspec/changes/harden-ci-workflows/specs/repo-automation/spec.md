# Spec Delta

## ADDED Requirements

### Requirement: Dependabot waits seven days on Go modules
`.github/dependabot.yml` SHALL give the `gomod` entry a cooldown of 7 days, so that a new version of a third-party Go module is proposed only when it is a week old. The weekly schedule and the ignore rules of the entry stay as they are.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: A Dependabot entry with no cooldown is refused

- **WHEN** `task workflows:scan` scans a tree whose `.github/dependabot.yml` holds an entry with no `cooldown`
- **THEN** the task fails, and its output names the audit `dependabot-cooldown` and the file

#### Scenario: The Go module entry has a cooldown

- **WHEN** `.github/dependabot.yml` is read
- **THEN** the `gomod` entry holds `cooldown` with `default-days: 7`
