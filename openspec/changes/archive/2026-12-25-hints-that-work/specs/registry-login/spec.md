## ADDED Requirements

### Requirement: A login hint is a command that works

When a registry refuses a fetch, the hint SHALL name the host that refused, with `+insecure` when the mapping serves it over plain HTTP, and one command for each host when it cannot tell which refused.

#### Scenario: Several hosts

- **WHEN** the dependencies are on several hosts and one refuses
- **THEN** the hint names that host
