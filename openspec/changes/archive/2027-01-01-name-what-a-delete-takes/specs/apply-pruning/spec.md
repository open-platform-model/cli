## ADDED Requirements

### Requirement: A first install takes marked objects back with one short line

When the existing OPM-managed resources of a first-time apply all carry an `opmodel.dev/keep` annotation that keeps them, `opm instance apply` and `opm module apply` SHALL print one short line with their number, that this apply takes them back, and SHALL NOT print the first-install warning. A dry run SHALL word it as what a real apply would do. The line SHALL NOT be a warning.

#### Scenario: Only marked objects are there

- **WHEN** an instance without a record is applied and the two of its three rendered resources that exist are marked
- **THEN** one line says that 2 marked objects are taken back, and the first-install warning is not printed

#### Scenario: Marked objects and others are there

- **WHEN** one of the two existing resources is marked and the other is not
- **THEN** the first-install warning names 1 of 3 resources and the short line is not printed

## MODIFIED Requirements

### Requirement: A first install over OPM-managed resources prints one warning

On a first-time apply (no `ModuleInstance` record), when one or more rendered resources already exist in the cluster with an OPM managed-by label, `opm instance apply` and `opm module apply` SHALL print one warning on the log stream before any rendered resource is applied. The warning SHALL give the number of such resources and the number of rendered resources. A resource that its `opmodel.dev/keep` annotation keeps SHALL NOT count as such a resource.

#### Scenario: Existing managed resources on a first install

- **WHEN** `opm instance apply` runs for an instance with no `ModuleInstance` record
- **AND** two of its three rendered resources already exist with the OPM managed-by label
- **THEN** the command SHALL print one warning that names 2 of 3 resources, the missing record and the Secret `opm.<name>.<id>`
- **AND** the warning SHALL NOT name `v1.0.0-beta.10`
- **AND** the apply SHALL go on and exit 0 when it succeeds
