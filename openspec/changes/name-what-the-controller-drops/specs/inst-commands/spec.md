## MODIFIED Requirements

### Requirement: opm instance diff renders a controller-owned instance with the controller runtime name

`opm instance diff` SHALL read the ModuleInstance of the instance before it renders. When the ModuleInstance exists and its `spec.owner` is not `cli`, the command SHALL render with the controller runtime name (`opm-controller`). With no ModuleInstance, or with `spec.owner: cli`, it SHALL render with the cli runtime name (`opm-cli`). It SHALL compare the live objects of a controller-owned instance with a build of its module version and values without what else its files set.

#### Scenario: Controller-owned instance shows no managed-by change

- **WHEN** the ModuleInstance of the instance has no `spec.owner`
- **AND** its live objects carry `app.kubernetes.io/managed-by: opm-controller`
- **AND** the instance file renders the same objects
- **THEN** `opm instance diff` SHALL print `No differences found` and exit 0

#### Scenario: Instance owned by the cli renders as the cli

- **WHEN** the ModuleInstance of the instance has `spec.owner: cli`
- **THEN** every rendered object SHALL carry `app.kubernetes.io/managed-by: opm-cli`

#### Scenario: Instance with no ModuleInstance renders as the cli

- **WHEN** no ModuleInstance of the instance exists
- **THEN** every rendered object SHALL carry `app.kubernetes.io/managed-by: opm-cli`

#### Scenario: A field that only the files set

- **WHEN** the files of a controller-owned instance set a field beside the values, and the live object does not have it
- **THEN** the diff SHALL NOT show it as a change of the object

## ADDED Requirements

### Requirement: Diff lists what the controller will not apply

For a controller-owned instance `opm instance diff` SHALL list on standard output, after the differences, each field and each object that only the files of the instance set, as one that the controller will not apply, in the form that `opm instance apply` uses. With such a field and no other difference it SHALL NOT print `No differences found`. The exit code SHALL NOT change.

#### Scenario: Only the files differ

- **WHEN** the files set a memory limit, and the live objects are what module and values give
- **THEN** the limit is listed as one that the controller will not apply, `No differences found` is not printed, and the command exits 0

#### Scenario: A changed value and a field of the files

- **WHEN** a value changed too
- **THEN** the change of the value is shown as a difference, and the field of the files only in the list

#### Scenario: An object that only the files have and that runs

- **WHEN** the instance tracks an object that only its files give
- **THEN** it is shown as orphaned, with what the controller does with it

### Requirement: Diff falls back to the files

When the build without the files fails, or the module comes from a local folder, `opm instance diff` SHALL compare the live objects with the build of the files. After a failed build it SHALL warn that the controller may not apply all that it shows. The exit code SHALL NOT change.

#### Scenario: The second build fails

- **WHEN** the build without the files fails
- **THEN** the command warns and compares the build of the files

#### Scenario: A local module

- **WHEN** the module of the files is replaced by a local folder
- **THEN** there is no second build and no warning about it
