## MODIFIED Requirements

### Requirement: The move to the controller is one write

The move to the controller SHALL write `spec.owner: controller`, `spec.serviceAccountName` when `--service-account` is given, and `spec.prune: true` when `spec.prune` is absent and the namespace has no annotation `opmodel.dev/prune` that the command could read, in one request. The request SHALL fail rather than write over a change of the spec, of the deletion state or of the recorded inventory made since the instance was read. No other field SHALL change, and a later `opm instance apply` SHALL keep all three.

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

#### Scenario: The namespace says something

- **WHEN** `spec.prune` is absent and the namespace has `opmodel.dev/prune`, with `"true"`, `"false"` or a value that is not allowed
- **THEN** the instance has `owner: controller` and no `spec.prune`

#### Scenario: The instance says it already

- **WHEN** `spec.prune` is `true` and the annotation says `"false"`
- **THEN** `spec.prune` stays `true`

### Requirement: The command says what the move did

After a move to the controller the command SHALL read the objects of the instance and say how many there are and how many were created, deleted, replaced or restarted since before the move, name each object that it could not read, say what a delete of the instance will now do with its objects, what decides that and, when it tracks PersistentVolumeClaims, what happens to those, and print the command that moves it back. A workload counts as restarted when its pod template changed.

#### Scenario: A healthy instance

- **WHEN** the controller changed nothing but who owns the objects
- **THEN** the output says that none was created, none deleted and none restarted

#### Scenario: An object may not be read

- **WHEN** one object cannot be read after the move
- **THEN** the output names it, makes no claim about it, and the move still counts as done

#### Scenario: Objects stay at a delete

- **WHEN** `spec.prune` is `false`
- **THEN** the output says that a delete of the instance leaves its objects running

#### Scenario: The namespace protects its objects

- **WHEN** the controller reports `status.prune` with `value: false` and `from: Namespace`
- **THEN** the output says that a delete leaves the objects running, and names `opmodel.dev/prune` and the namespace

#### Scenario: The namespace says that they go

- **WHEN** it reports `value: true` and `from: Namespace`
- **THEN** the output says that a delete removes the objects, and names `opmodel.dev/prune` and the namespace

#### Scenario: The controller has not said it yet

- **WHEN** the CRD has `status.prune` and the instance has none, as right after an upgrade of the controller
- **THEN** the output says that a delete may remove the objects, because the controller has not looked at the last change yet

#### Scenario: The controller says it a moment after its success

- **WHEN** `status.observedGeneration` or `status.prune` follows within 3 seconds after `Ready=True`
- **THEN** the output says what the controller answered

#### Scenario: The annotation changed during the move

- **WHEN** the annotation that the namespace has at the end is not the one that the controller reported
- **THEN** the output says that a delete may remove the objects

#### Scenario: A controller without that report

- **WHEN** the CRD has no `status.prune`, the annotation says `"true"` and `spec.prune` is absent
- **THEN** the output says that a delete leaves the objects running, because `spec.prune` is not set

#### Scenario: The annotation has a value that is not allowed

- **WHEN** `status.prune.message` says so
- **THEN** the output has that message, and says that a delete leaves the objects running

#### Scenario: A marked object

- **WHEN** a delete removes the objects, one of them carries `opmodel.dev/keep=true` and the controller knows the mark
- **THEN** the output says that the marked one stays

### Requirement: A right that the controller does not use yet only warns

A missing `list` or `watch` SHALL only warn, and so SHALL a missing `delete` while `spec.prune` is `false` or the annotation `opmodel.dev/prune` of the namespace keeps the objects. An account that holds `get`, `patch` or `delete` only for the objects by their names SHALL count as holding it.

#### Scenario: Only list and watch are missing

- **WHEN** the account lacks nothing but `list` and `watch`
- **THEN** the command warns and names them, and the move goes on

#### Scenario: Delete is missing and objects stay

- **WHEN** the account lacks only `delete` and `spec.prune` is `false`
- **THEN** the command warns, and the move goes on

#### Scenario: Rights by name

- **WHEN** the account may `patch` the Deployment `web` by its name only, and it is the only Deployment of the app
- **THEN** `patch` does not count as missing

#### Scenario: Delete is missing and the namespace protects its objects

- **WHEN** the account lacks only `delete`, `spec.prune` is absent or `true`, and the namespace has `opmodel.dev/prune: "false"`
- **THEN** the command warns, and the move goes on

## ADDED Requirements

### Requirement: A suspended namespace refuses the move to the controller

When the namespace of the instance has an annotation `opmodel.dev/suspend` that suspends, a move to the controller and its dry run SHALL change nothing and exit 2, also with `--force`, and show the other checks as well. The output SHALL name the namespace, the annotation and the command that takes it off. When the caller may not read the namespace, the command SHALL warn and go on; any other failure of that read SHALL be a check without an answer.

#### Scenario: Suspended

- **WHEN** the namespace has `opmodel.dev/suspend: "true"` and the instance is of the CLI
- **THEN** `--to controller` exits 2 with and without `--force`, and the ModuleInstance is as before

#### Scenario: A value that is not allowed

- **WHEN** the value is `ture`
- **THEN** the command exits 2, names the value and says which are allowed

#### Scenario: A value that says no

- **WHEN** the value is `"false"`
- **THEN** the move goes on

#### Scenario: No right to read the namespace

- **WHEN** the read of the namespace is denied
- **THEN** the command warns, and the move goes on

#### Scenario: The read gets no answer

- **WHEN** the read of the namespace gets no answer
- **THEN** the command writes nothing and exits 3

#### Scenario: Suspended during the move

- **WHEN** the annotation is set after the checks, and the controller reports `Ready=False` with the reason `Suspended`
- **THEN** the instance goes back to the CLI at once, with the message of the controller

### Requirement: An instance leaves a namespace whatever its annotations say

`--to cli` SHALL NOT be refused for an annotation of the namespace, and SHALL NOT delete or change an object because of one.

#### Scenario: Out of a suspended namespace

- **WHEN** an instance of the controller is moved with `--to cli` in a suspended namespace
- **THEN** the command exits 0, and the instance has `owner: cli` and no finalizer of the controller

#### Scenario: A namespace that says that objects go, while nobody has the instance

- **WHEN** the namespace has `opmodel.dev/prune: "true"` and no controller runs
- **THEN** `--to cli` exits 0, and no object of the instance was deleted

### Requirement: The checks know what the namespace says about deleting

An object that the instance tracks and its module no longer has SHALL be a difference only when the controller would delete it: not while the annotation `opmodel.dev/prune` of the namespace says no or has a value that is not allowed, unless `spec.prune` is `true` and the controller is older than 1.8.0 or does not say its version, because that one follows `spec.prune` alone. The check of the right to `delete` SHALL judge by the same answer.

#### Scenario: A protected namespace

- **WHEN** the instance tracks a ConfigMap that the build does not have, and the namespace has `opmodel.dev/prune: "false"`
- **THEN** it is no difference, and the move goes on

#### Scenario: A protected namespace and a controller that does not know it

- **WHEN** the controller is older than 1.8.0 and `spec.prune` is `true`
- **THEN** the ConfigMap is shown as one that the controller would delete, and the command exits 2 without `--force`
