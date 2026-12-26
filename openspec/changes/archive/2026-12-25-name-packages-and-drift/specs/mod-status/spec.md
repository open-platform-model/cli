## ADDED Requirements

### Requirement: An app that a ModulePackage installs is named

When no ModuleInstance matches, the instance commands SHALL name the ModulePackage that installs the app, if one does, and keep the exit code for not found.

#### Scenario: Status of a package app

- **WHEN** `instance status` names an app that only a ModulePackage installs
- **THEN** the output names the ModulePackage and the exit code is 5

### Requirement: Status shows drift

`instance status` SHALL print the message of a current `Drifted` condition of a controller-managed instance, also when it is Ready.

#### Scenario: Drifted and Ready

- **WHEN** the instance is Ready and Drifted
- **THEN** the table output holds the drift message
