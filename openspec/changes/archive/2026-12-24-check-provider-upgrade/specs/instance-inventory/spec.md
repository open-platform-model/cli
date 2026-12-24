# Spec Delta

## ADDED Requirements

### Requirement: The CLI records the contracts that an instance requires

On apply in CLI-executor mode, the CLI SHALL write `status.requiredContracts` with the required contracts of the render result, in the status write of the inventory. An empty list SHALL be written as an empty list, so that it clears an earlier value. When the installed `ModuleInstance` CRD has no such field, the CLI SHALL leave it out, and SHALL warn when the instance requires contracts.

#### Scenario: Required contracts are recorded

- **WHEN** an apply renders an instance that requires two contracts
- **THEN** `status.requiredContracts` SHALL list both

#### Scenario: Empty list clears an earlier value

- **WHEN** the render requires no contract
- **THEN** the status write SHALL carry `status.requiredContracts: []`

#### Scenario: CRD without the field

- **WHEN** the installed CRD schema has no `status.requiredContracts`
- **THEN** apply SHALL succeed, write the status without the field and warn
