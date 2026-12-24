## MODIFIED Requirements

### Requirement: opm platform check reports the defined contracts, their implementations and the provider-fulfilled contracts nothing requires

`opm platform check` SHALL report, from the contract inventory of the platform built through the kernel: the three verdicts first, then the count of defined contracts and the contracts something is wrong with. A provider-fulfilled contract that nothing implements is always listed; every other contract that nothing implements is counted in one line that names `--verbose`. With `--verbose` it SHALL also list every defined contract with its defining catalog and its implementations.

#### Scenario: A healthy platform reports clean

- **WHEN** `opm platform check` runs against a platform whose enabled catalogs define contracts that are each implemented exactly once and whose transformers sharing a contract are discriminated
- **THEN** the report states that nothing is unfulfilled, nothing over-subscribed and nothing comparable, and the command exits 0

#### Scenario: The report names the defining catalog

- **WHEN** a contract is defined by an enabled catalog and `--verbose` is given
- **THEN** the report shows that catalog's registry key beside the contract key

#### Scenario: Contracts that nothing implements are counted

- **WHEN** the command runs without `--verbose` and defined contracts that are not provider-fulfilled have no implementation
- **THEN** one line gives their number and names `--verbose`

#### Scenario: A contract with nothing wrong is not listed

- **WHEN** the command runs without `--verbose` and a defined contract has no problem
- **THEN** the report counts it, does not list it, and says that `--verbose` lists it
