## ADDED Requirements

### Requirement: `opm instance handoff` moves an instance to the owner that `--to` names

`opm instance handoff <name> --to controller|cli` SHALL move one instance between the CLI and the controller. `--to` SHALL be required and take exactly these two values. The instance SHALL be named as for the other commands that read the cluster. Progress and results SHALL go to standard error, and nothing to standard output.

#### Scenario: No target

- **WHEN** the command runs without `--to`, or with another value
- **THEN** it exits 1, names the two values and reads nothing from the cluster

#### Scenario: No such instance

- **WHEN** no ModuleInstance has that name in the namespace
- **THEN** it exits 5

#### Scenario: An account for the CLI

- **WHEN** `--to cli` is combined with `--service-account`
- **THEN** it exits 1 and changes nothing

#### Scenario: An instance that is being deleted

- **WHEN** the ModuleInstance has a deletion timestamp
- **THEN** it exits 2 and changes nothing

#### Scenario: A CLI older than the controller

- **WHEN** the CLI is of an earlier minor version than the controller that serves the cluster
- **THEN** the command is refused as `opm instance apply` is, and changes nothing

### Requirement: The move to the controller is one write

The move to the controller SHALL write `spec.owner: controller`, `spec.serviceAccountName` when `--service-account` is given, and `spec.prune: true` when `spec.prune` is absent, in one request. The request SHALL fail rather than write over a change of the spec, of the deletion state or of the recorded inventory made since the instance was read. No other field SHALL change, and a later `opm instance apply` SHALL keep all three.

#### Scenario: An instance that says nothing about prune

- **WHEN** an instance without `spec.prune` and `spec.serviceAccountName` is moved with `--service-account shop-applier`
- **THEN** it has `owner: controller`, `serviceAccountName: shop-applier` and `prune: true`, and the same module and values

#### Scenario: An instance that says no

- **WHEN** `spec.prune` is `false`
- **THEN** it stays `false`

#### Scenario: No account on the command line

- **WHEN** the flag is not given
- **THEN** `spec.serviceAccountName` stays as it is, set or absent

#### Scenario: The spec changed in between

- **WHEN** the spec changes between the read and the write
- **THEN** the command changes nothing, says so and exits 1

#### Scenario: Only the status changed in between

- **WHEN** the controller writes a condition between the read and the write
- **THEN** the move goes on

### Requirement: The move to the controller ends when the controller has applied the instance

After the write the command SHALL wait, bounded by `--timeout` (default 5m), until the controller reports `Ready=True` for the generation that the write made. Conditions for an earlier generation SHALL NOT end the wait. A read that fails SHALL be tried again. The command SHALL NOT wait for `Healthy`.

#### Scenario: The controller applies it

- **WHEN** `Ready` becomes `True` for the new generation
- **THEN** the command exits 0

#### Scenario: A report from before the move

- **WHEN** the instance still carries `Stalled=True` of an earlier generation
- **THEN** the wait goes on

#### Scenario: The time is up

- **WHEN** no such report comes within `--timeout`
- **THEN** the command exits 1 with what the controller said last

### Requirement: The wait of a move ends early only when the controller does not go on by itself

The wait SHALL end at once, as a failure, when the controller reports for the awaited generation `Stalled=True`, or `Ready=False` with the reason `Suspended` or `NotTakenOver`. Any other `Ready=False` SHALL NOT end it, because the controller tries again. It SHALL also end when the instance is gone, is being deleted or has another owner.

#### Scenario: A first try fails

- **WHEN** `Ready` is `False` without `Stalled` and becomes `True` later
- **THEN** the command exits 0

#### Scenario: The controller gives up

- **WHEN** `Stalled` is `True` for the new generation
- **THEN** the command exits 1 at once, with the reason and the message of the controller

#### Scenario: Somebody else changes the owner

- **WHEN** `spec.owner` is no longer `controller` while the command waits
- **THEN** it stops, says so, writes nothing and exits 1

### Requirement: The command says what the move did

After a move to the controller the command SHALL read the objects of the instance and say how many there are and how many were created, deleted, replaced or restarted since before the move, name each object that it could not read, say what a delete of the instance will now do with its objects and, when it tracks PersistentVolumeClaims, with those, and print the command that moves it back. A workload counts as restarted when its pod template changed.

#### Scenario: A healthy instance

- **WHEN** the controller changed nothing but who owns the objects
- **THEN** the output says that none was created, none deleted and none restarted

#### Scenario: An object may not be read

- **WHEN** one object cannot be read after the move
- **THEN** the output names it, makes no claim about it, and the move still counts as done

#### Scenario: Objects stay at a delete

- **WHEN** `spec.prune` is `false`
- **THEN** the output says that a delete of the instance leaves its objects running

### Requirement: The move to the CLI lets the controller finish and then removes its finalizer

The move to the CLI SHALL write `spec.owner: cli`, wait until the controller has acknowledged it as `opm instance delete` does, and remove only the finalizer `opmodel.dev/cleanup`. It SHALL write to no object of the instance, and SHALL leave `spec.serviceAccountName` and `spec.prune` as they are. The finalizer SHALL be removed only while the owner is `cli`.

#### Scenario: The way back

- **WHEN** an instance of the controller is moved with `--to cli`
- **THEN** it has `owner: cli`, no finalizer of the controller, every other finalizer, and the same objects

#### Scenario: A controller that runs and does not answer

- **WHEN** the acknowledgement does not come within `--timeout`
- **THEN** the finalizer stays, and the command exits 1, says that the CLI owns the instance, that the controller may still be writing, and that the same command goes on from there

#### Scenario: No controller runs

- **WHEN** there is no controller Deployment, or it asks for no replica
- **THEN** the command does not wait, removes the finalizer and exits 0

#### Scenario: Nobody can tell whether a controller runs

- **WHEN** the caller may not read the controller Deployment and no acknowledgement comes within 15 seconds
- **THEN** the command warns, removes the finalizer and exits 0

#### Scenario: A controller that never took it over

- **WHEN** the instance has no finalizer of the controller and no acknowledgement comes within 10 seconds
- **THEN** the command warns and exits 0

#### Scenario: The owner changes again during the wait

- **WHEN** `spec.owner` is no longer `cli` before the finalizer is removed
- **THEN** the finalizer stays and the command exits 1

### Requirement: An instance that is there already needs no move

When the instance has the wanted owner already, the command SHALL NOT write the owner again. It SHALL finish what an interrupted move left: wait for the controller, or remove the finalizer.

#### Scenario: The CLI has it

- **WHEN** `--to cli` runs for an instance with `owner: cli` and no finalizer of the controller
- **THEN** it writes nothing, says so and exits 0

#### Scenario: The way back was interrupted

- **WHEN** `--to cli` runs for an instance with `owner: cli` that still has the finalizer
- **THEN** it waits for the acknowledgement and removes the finalizer

#### Scenario: The controller has it

- **WHEN** `--to controller` runs for an instance of the controller, also one without `spec.owner`
- **THEN** it writes nothing, waits for the report on the present generation and exits by it

#### Scenario: The controller has it with another account

- **WHEN** `--service-account` names another account than the instance has, and the controller is the owner
- **THEN** the command exits 2, writes nothing and names both accounts
