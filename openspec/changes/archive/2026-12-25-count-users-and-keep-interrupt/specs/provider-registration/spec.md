## ADDED Requirements

### Requirement: A skipped contract is no use of a provider

The delete check of a provider SHALL NOT count a contract that a CLI-owned instance records as skipped.

#### Scenario: Instance applied without the provider

- **WHEN** a CLI-owned instance was applied with the contract skipped, and the provider is deleted
- **THEN** that instance is not named as a user
