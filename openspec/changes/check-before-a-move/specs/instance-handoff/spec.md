## ADDED Requirements

### Requirement: All checks run before the first write

`opm instance handoff` SHALL run every check of the move before it writes anything, print one line for each to standard error, and show all that failed together. When one fails it SHALL write nothing, say that nothing was changed and exit 2. A check whose request fails SHALL NOT count as passed: the command then writes nothing and exits with the code of that request, unless another check refused. When the instance has the wanted owner already, the checks SHALL NOT run.

#### Scenario: Two reasons at once

- **WHEN** the instance is suspended and its Deployment was scaled by hand
- **THEN** the output names both, and the command exits 2

#### Scenario: The live object cannot be read

- **WHEN** the read of one object of the app gets no answer, or is denied
- **THEN** the command writes nothing, names the object, and exits 3 or 4

#### Scenario: The controller has it already

- **WHEN** `--to controller` runs for a suspended instance of the controller
- **THEN** no check refuses it, and the command waits for the controller as before

### Requirement: A running app that differs from its record stops the move to the controller

The command SHALL build the app from the ModuleInstance alone, without a file of the user, and compare it with the running objects as the API server would store it. Each difference SHALL stop the move and be shown with its object, its field in the form that `kubectl` prints in a conflict, and the value before and after. A value of a Secret SHALL NOT be printed. `--force` SHALL accept these differences. Fields that the build does not set and the CLI did not apply SHALL NOT be differences.

#### Scenario: Scaled by hand

- **WHEN** the module gives one replica and `kubectl scale` set two
- **THEN** the command exits 2, shows `.spec.replicas  2 -> 1` and names `--force`

#### Scenario: Accepted

- **WHEN** the same command runs with `--force`
- **THEN** the output shows the difference as accepted, and the move goes on

#### Scenario: Something the module does not set

- **WHEN** somebody added an environment variable or an annotation by hand that the module does not have
- **THEN** it is no difference

#### Scenario: An object is missing

- **WHEN** somebody deleted an object of the app
- **THEN** the command shows it as one that the controller would create, and exits 2 without `--force`

#### Scenario: An object that the module no longer has

- **WHEN** the instance tracks an object that the build does not have
- **THEN** the command shows it as one that the controller would delete, and exits 2 without `--force`

#### Scenario: A claim that stays

- **WHEN** that object is a PersistentVolumeClaim and `spec.dataPolicy` is not `Delete`
- **THEN** it is no difference

#### Scenario: No right to send a dry run

- **WHEN** the caller may read the objects and may not patch them
- **THEN** the command warns, compares the fields that the build sets, and still finds the replicas

### Requirement: Fields that only the files of the instance set stop the move

A field that the CLI applied and the build from the ModuleInstance does not give, or gives with another value, comes from the files of the instance. The command SHALL name each such field, never its value, the annotation `opmodel.dev/keep` first, and refuse the move also with `--force`. An object that only the files bring SHALL be named as a whole. When the build has the digest of the last apply, no field SHALL be taken for one of the files.

#### Scenario: A memory limit

- **WHEN** the files set a memory limit that the module has no setting for
- **THEN** the command exits 2 with and without `--force`, and names `.spec.template.spec.containers[name="web"].resources.limits.memory`

#### Scenario: Both kinds at once

- **WHEN** the same Deployment was also scaled by hand
- **THEN** the output shows the limit as one of the files and the replicas as a difference, and with `--force` only the limit refuses

#### Scenario: A whole object

- **WHEN** the files add an autoscaler
- **THEN** the output names the HorizontalPodAutoscaler

### Requirement: A move to the controller that cannot end well is refused

The command SHALL refuse a move to the controller, also with `--force`, when no controller Deployment asks for a replica or none of its pods is ready, when `spec.suspend` is `true`, and when the last apply did not finish. When the caller may not read the Deployment of the controller, the command SHALL warn and go on.

#### Scenario: The controller is scaled to zero

- **WHEN** the Deployment of the controller asks for no replica
- **THEN** the command exits 2 and says how to start it

#### Scenario: No controller is installed

- **WHEN** there is no Deployment of the controller
- **THEN** the command exits 2

#### Scenario: Nobody can tell

- **WHEN** the caller may not read that Deployment
- **THEN** the command warns, and the move goes on

#### Scenario: An apply that did not finish

- **WHEN** the record shows that the last apply ended partly
- **THEN** the command exits 2 and says to run `opm instance apply` first

### Requirement: An app that the controller cannot build or apply is not moved to it

The command SHALL refuse a move to the controller, also with `--force`, when the module came from local files, is not in the registry or does not build with the recorded values, when the app would start on another disk than the one that holds its data, and when the cluster refuses an object that the controller would apply.

#### Scenario: A module from local files

- **WHEN** the instance was applied from a module on disk
- **THEN** the command exits 2, builds nothing, and says to publish the module

#### Scenario: The registry does not answer

- **WHEN** the module cannot be fetched because the registry gives no answer
- **THEN** the command writes nothing and exits 3

#### Scenario: Another disk

- **WHEN** the build would start a StatefulSet on another PersistentVolumeClaim than the one that holds its data
- **THEN** the command exits 2 with the reason that `opm instance apply` gives

### Requirement: A move to the CLI that Git or the platform would undo is refused

The command SHALL refuse `--to cli` for an instance of the controller whose ModuleInstance is written by Flux or Argo CD, and for one that registers a provider. It SHALL name the program, or the registration.

#### Scenario: Flux

- **WHEN** the ModuleInstance has the labels that Flux sets
- **THEN** the command exits 2, names Flux and says to change the owner in Git

#### Scenario: A provider

- **WHEN** the instance tracks a `TransformerRegistration`
- **THEN** the command exits 2

### Requirement: The instance of the controller is never moved

The command SHALL refuse both directions for the ModuleInstance of the controller itself.

#### Scenario: Either direction

- **WHEN** the instance is `opm-controller` in the namespace `opm-system`
- **THEN** the command exits 2 and runs no other check

### Requirement: The move names a provider that the controller registers

A `TransformerRegistration` in the build SHALL NOT be a difference. The command SHALL say that the controller will register the provider. When such a move fails after the controller registered it, the command SHALL say that the registration stays.

#### Scenario: A provider goes to the controller

- **WHEN** the build holds a `TransformerRegistration` that is not in the cluster
- **THEN** the output names it, and the move goes on without `--force`

### Requirement: `--dry-run` runs the checks and writes nothing

With `--dry-run` the command SHALL run the checks, write nothing, wait for nothing, and exit 0 when the move can go ahead and else as the checks say. The checks that it passes SHALL be those of the move.

#### Scenario: The move can go ahead

- **WHEN** all checks pass
- **THEN** the command says that nothing was changed and exits 0

#### Scenario: A check refuses

- **WHEN** one does not
- **THEN** the command exits 2

#### Scenario: Already there

- **WHEN** the instance has the wanted owner
- **THEN** the command says so, does not wait, and exits 0
