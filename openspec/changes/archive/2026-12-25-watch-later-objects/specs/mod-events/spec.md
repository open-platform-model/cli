## MODIFIED Requirements

### Requirement: Events support watch mode for real-time streaming

The command SHALL support a `--watch` flag that streams new events in real-time using the Kubernetes Watch API. Watch mode SHALL append new events to the terminal output (streaming style, not clear-and-redraw).

The set of objects SHALL grow with later objects the set owns and with objects of the instance created again. Watch mode SHALL exit cleanly on SIGINT/SIGTERM with exit code 0.

#### Scenario: Watch mode streams new events

- **WHEN** the user runs `opm instance events my-app -n prod --watch`
- **AND** a new event occurs for a resource in the instance
- **THEN** the event SHALL be appended to the terminal output

#### Scenario: Watch mode filters by UID set

- **WHEN** watch mode is active
- **AND** an event occurs for a resource not in the instance's UID set
- **THEN** the event SHALL NOT be displayed

#### Scenario: Watch mode respects --type filter

- **WHEN** the user runs `opm instance events my-app -n prod --watch --type Warning`
- **AND** a `Normal` event occurs
- **THEN** the event SHALL NOT be displayed

#### Scenario: Watch mode exits cleanly on interrupt

- **WHEN** the user presses Ctrl+C during watch mode
- **THEN** the command SHALL exit with code 0

#### Scenario: Watch mode follows later objects

- **WHEN** watch mode is active and a rollout creates a new ReplicaSet and Pod
- **THEN** their events SHALL be shown
