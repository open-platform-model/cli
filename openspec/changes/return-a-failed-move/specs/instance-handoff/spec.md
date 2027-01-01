## ADDED Requirements

### Requirement: A move to the controller that fails is taken back

When a move to the controller that this run wrote does not end well, the command SHALL give `spec.owner`, `spec.serviceAccountName` and `spec.prune` the values from before, absent ones included, wait until the controller has let go, and remove the finalizer `opmodel.dev/cleanup`. It SHALL change no other field, name the reason of the failure and exit with a failure code.

#### Scenario: The controller gives up

- **WHEN** the controller reports `Stalled=True` for the generation of the move
- **THEN** the instance has the spec from before and no finalizer of the controller, and the command exits 1 with the reason and the message of the controller

#### Scenario: The time is up

- **WHEN** the controller has not applied the instance within `--timeout`
- **THEN** the instance is taken back, and the command exits 1 with what the controller said last

#### Scenario: Ctrl-C

- **WHEN** the command is interrupted while it waits for the controller
- **THEN** the instance is taken back before the command ends, and the command says that it was interrupted and exits 1

#### Scenario: The answer to the write is lost

- **WHEN** the write of the move got no answer and the record shows that it arrived
- **THEN** the move goes on, and is taken back when it fails

#### Scenario: Somebody changed a value in the meantime

- **WHEN** `spec.values` or `spec.module` was changed during the wait
- **THEN** that change stays, and only the three fields go back

### Requirement: The command tells why the controller does not get on

While it waits, the command SHALL tell of a failed try that the controller reports for the generation of the move, each reason once. At the time limit it SHALL name what the controller reported last for that generation, and say so when it reported nothing. It SHALL NOT show a report on an earlier generation as the answer.

#### Scenario: A try fails and a later one does not

- **WHEN** the controller reports `Ready=False` with the same reason twice and then `Ready=True`
- **THEN** the output shows the reason and the message once, and the command exits 0

#### Scenario: Only an old report

- **WHEN** the time is up and the last report is on the generation before the move
- **THEN** the output says that the controller reported nothing about this move

### Requirement: A failed move is not taken back over somebody else's change

The command SHALL write nothing more when, after its write, the owner, the ServiceAccount or `spec.prune` is another one than it wrote, or when the instance is gone, is being deleted or was created again. It SHALL say what it found and exit 1. It SHALL also take nothing back when the controller had the instance before the run.

#### Scenario: Somebody took it back already

- **WHEN** the owner is `cli` again when the move fails
- **THEN** the command writes nothing and says so

#### Scenario: A second run

- **WHEN** `--to controller` runs for an instance that the controller has already, and the controller gives up
- **THEN** the instance stays with the controller, and the output names the command that takes it back

### Requirement: The command says so when a failed move cannot be taken back in full

When the write that takes the instance back fails, the command SHALL try it again for at least 20 seconds while the cluster gives no answer, and then say that the controller still has the instance. When the controller does not let go within one minute, the finalizer SHALL stay, and the command SHALL say so. In both cases it SHALL name the command that finishes it. When objects were created, deleted, replaced or restarted during the failed move, it SHALL say how many.

#### Scenario: The cluster is not reachable

- **WHEN** no request gets an answer after the move
- **THEN** the command exits 3, says that the instance can still be with the controller and prints `opm instance handoff <name> -n <namespace> --to cli`

#### Scenario: The connection comes back

- **WHEN** the first tries to take the instance back get no answer and a later one does
- **THEN** the instance is taken back

#### Scenario: The write is refused

- **WHEN** the cluster refuses the write that takes the instance back
- **THEN** the command exits 1 with both reasons, of the move and of the refusal, and the same command

#### Scenario: One object was changed before it failed

- **WHEN** the controller restarted a workload and then failed
- **THEN** the output says that one object was restarted

### Requirement: The move counts as done only when the controller can change the objects

`Ready=True` SHALL NOT end the move as a success while the controller reports for that generation `Drifted=Unknown` with the reason `DriftCheckForbidden`: that is a failure at once. Nor SHALL it while an object of the instance that named the CLI in `app.kubernetes.io/managed-by` before still does, unless the object is a finished Job or could not be read: then the wait goes on. `Ready=False` with the reason `NotTakenOver` for that generation SHALL be a failure at once as well.

#### Scenario: The cluster refuses the objects to the controller for good

- **WHEN** the controller reports `Ready=False` with the reason `NotTakenOver` and no `Stalled`
- **THEN** the instance goes back to the CLI at once, and the output has the message of the controller

#### Scenario: An account that may only read

- **WHEN** `Ready` is `True` and `Drifted` is `Unknown` with the reason `DriftCheckForbidden`
- **THEN** the move has failed, with the message of that condition

#### Scenario: The label follows later

- **WHEN** `Ready` is `True`, one object still names the CLI, and names the controller at a later read
- **THEN** the command goes on waiting and then exits 0

#### Scenario: A finished Job

- **WHEN** only a finished Job still names the CLI
- **THEN** the command exits 0

## MODIFIED Requirements

### Requirement: The move to the CLI lets the controller finish and then removes its finalizer

The move to the CLI SHALL write `spec.owner: cli`, wait until the controller has acknowledged it as `opm instance delete` does, and remove only the finalizer `opmodel.dev/cleanup`. It SHALL write to no object of the instance, and SHALL leave `spec.serviceAccountName` and `spec.prune` as they are. The finalizer SHALL be removed only while the owner is `cli`. While no pod of the controller is ready, it SHALL wait 15 seconds at most.

#### Scenario: The way back

- **WHEN** an instance of the controller is moved with `--to cli`
- **THEN** it has `owner: cli`, no finalizer of the controller, every other finalizer, and the same objects

#### Scenario: A controller that runs and does not answer

- **WHEN** a pod of the controller is ready and the acknowledgement does not come within `--timeout`
- **THEN** the finalizer stays, and the command exits 1, says that the CLI owns the instance, that the controller may still be writing, and that the same command goes on from there

#### Scenario: A controller that does not start

- **WHEN** the Deployment asks for a replica, none is ready for 15 seconds and no acknowledgement comes
- **THEN** the command warns, removes the finalizer and exits 0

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
