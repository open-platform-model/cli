## MODIFIED Requirements

### Requirement: A running app that differs from its record stops the move to the controller

The command SHALL build the app from the ModuleInstance alone, without a file of the user, and compare it with the running objects as the API server would store it. Each difference SHALL stop the move and be shown with its object, its field in the form that `kubectl` prints in a conflict, and the value before and after. A value of a Secret SHALL NOT be printed. `--force` SHALL accept these differences. Fields that the build does not set and the CLI did not apply SHALL NOT be differences, and neither SHALL what the controller leaves because of a mark `opmodel.dev/keep`.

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

#### Scenario: A mark set by hand where the module has another value

- **WHEN** the module sets `opmodel.dev/keep: "false"` on an object that somebody marked with `true` by hand, and the controller knows the mark
- **THEN** it is no difference, and the mark is there after the move

#### Scenario: A controller that would write over the mark

- **WHEN** the controller of the same app is older than 1.7.0
- **THEN** the command shows the annotation as a difference, and exits 2 without `--force`

#### Scenario: A marked object that the module no longer has

- **WHEN** the instance tracks a marked object that the build does not have, and the controller knows the mark
- **THEN** it is no difference, and the command warns that the object stays and that nobody tracks it after the move

#### Scenario: The same with a controller that does not know the mark

- **WHEN** the controller is older than 1.7.0 or does not say its version
- **THEN** the command shows the object as one that the controller would delete

### Requirement: Fields that only the files of the instance set stop the move

A field that the CLI applied and the build from the ModuleInstance does not give, or gives with another value, comes from the files of the instance. The command SHALL name each such field, never its value, the annotation `opmodel.dev/keep` first, and refuse the move also with `--force`. An object that only the files bring SHALL be named as a whole. A mark that somebody also set by hand stays and SHALL NOT be named. When the build has the digest of the last apply, no field SHALL be taken for one of the files.

#### Scenario: A memory limit

- **WHEN** the files set a memory limit that the module has no setting for
- **THEN** the command exits 2 with and without `--force`, and names `.spec.template.spec.containers[name="web"].resources.limits.memory`

#### Scenario: Both kinds at once

- **WHEN** the same Deployment was also scaled by hand
- **THEN** the output shows the limit as one of the files and the replicas as a difference, and with `--force` only the limit refuses

#### Scenario: A whole object

- **WHEN** the files add an autoscaler
- **THEN** the output names the HorizontalPodAutoscaler

#### Scenario: A mark of the files

- **WHEN** only the CLI holds `opmodel.dev/keep` on an object, and the build does not set it
- **THEN** the command exits 2 with and without `--force`, and names the annotation first

#### Scenario: A mark of the files that somebody also set by hand

- **WHEN** another field manager holds the annotation too
- **THEN** it refuses nothing, and the mark is there after the move

### Requirement: The move counts as done only when the controller can change the objects

`Ready=True` SHALL NOT end the move as a success while the controller reports for that generation `Drifted=Unknown` with the reason `DriftCheckForbidden`: that is a failure at once. Nor SHALL it while an object of the instance that named the CLI in `app.kubernetes.io/managed-by` before still does, unless the object is a finished Job, could not be read, or is not in the inventory that the controller recorded: then the wait goes on. `Ready=False` with the reason `NotTakenOver` for that generation SHALL be a failure at once as well.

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

#### Scenario: An object that the controller leaves out

- **WHEN** a marked object that the module no longer has still names the CLI, and the controller reports `Ready=True` with an inventory without it
- **THEN** the command exits 0
