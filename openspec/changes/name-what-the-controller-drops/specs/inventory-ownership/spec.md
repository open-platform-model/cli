## ADDED Requirements

### Requirement: An apply names what the controller will not apply

Before `opm instance apply` writes the spec of an instance of the controller, and on a dry run, it SHALL warn of each field that only the files of the instance set: a field that a build of the same module version and values without the files does not have, or has with another value. The warning SHALL give kind and name of the object and the path of the field as `kubectl` prints it, and SHALL NOT print a value. The apply SHALL then go on, with the exit code that it has without the warning.

#### Scenario: A memory limit in the files

- **WHEN** the files set a memory limit on a container, and the module gives the container without one
- **THEN** the command names the Deployment and the path of the limit, writes module and values, and exits 0 when the controller is ready

#### Scenario: An object that only the files have

- **WHEN** the files add a ConfigMap
- **THEN** the ConfigMap is named as a whole, once

#### Scenario: A mark that keeps an object

- **WHEN** the files set the annotation `opmodel.dev/keep` and other fields
- **THEN** the annotation is named first

#### Scenario: What the module or a value brings

- **WHEN** a new module version or a changed value brings a field that the running object does not have
- **THEN** it is not named

#### Scenario: Files without such fields

- **WHEN** the files set the module and the values only
- **THEN** the output is as without this requirement

#### Scenario: Another platform than that of the cluster

- **WHEN** the build of the files used `--platform`, or the catalogs that the files pin because the Platform cannot be read
- **THEN** the second build uses the same platform, and nothing that comes from it is named

#### Scenario: Dry run

- **WHEN** `--dry-run` is given
- **THEN** the same fields are named, and nothing is written

#### Scenario: Secret

- **WHEN** the files set a key of a Secret
- **THEN** its path is named, and its value does not show

### Requirement: An apply goes on when it cannot tell what the files add

When the build without the files fails, `opm instance apply` SHALL warn that it cannot say which fields the controller will not apply, and SHALL go on. An interrupt during that build SHALL end the command before anything is written.

#### Scenario: The second build fails

- **WHEN** the build without the files fails
- **THEN** the command warns, writes module and values, and its exit code follows the controller

#### Scenario: Interrupt

- **WHEN** the command is interrupted during the second build
- **THEN** the spec is not written

### Requirement: The checks of an apply use what the controller will apply

For an instance of the controller the check for empty disks, the refusal of an empty render and the list of what the controller removes SHALL use the build without the files when there is one.

#### Scenario: An object that only the files have is tracked

- **WHEN** the instance tracks a ConfigMap that only its files give, and `spec.prune` is true
- **THEN** the dry run lists it as one that the controller would remove

### Requirement: Other applies are not built twice

`opm module apply`, and `opm instance apply` of an instance of the CLI, SHALL NOT build a second time and SHALL print nothing of this.

#### Scenario: An instance of the CLI

- **WHEN** the files of an instance of the CLI set a memory limit
- **THEN** it is applied, and nothing says that it is not
