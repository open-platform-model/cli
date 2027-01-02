## ADDED Requirements

### Requirement: `opm instance rollback` brings a version of an instance back

`opm instance rollback <name> <revision>` SHALL build the version of that revision from the record alone: its module at its version from the registry, with its values, and with the catalogs that it notes where the cluster has no `Platform`. It SHALL apply that build with the checks, the pruning and the record of `opm instance apply`. Afterwards the record SHALL hold the module, the version and the values of that revision.

#### Scenario: Back to an earlier value

- **WHEN** revision 1 has port 80, revision 2 has port 8080, and the command goes to 1
- **THEN** every object is as revision 1 describes it, and `spec.module` and `spec.values` are those of revision 1

#### Scenario: What the newer version added

- **WHEN** revision 2 brought a ConfigMap and a PersistentVolumeClaim that revision 1 does not have
- **THEN** the ConfigMap is deleted, and the claim stays and is named

#### Scenario: Another module path

- **WHEN** revision 1 has another module path than the record has now
- **THEN** the build uses the path of revision 1

#### Scenario: A revision without values

- **WHEN** the revision has no values and the record has some
- **THEN** the build gets no values, and not those of the record

#### Scenario: No Platform in the cluster

- **WHEN** the revision notes a catalog version and the module pins another one
- **THEN** the build uses the one of the revision

#### Scenario: A Platform in the cluster

- **WHEN** the cluster has a `Platform`
- **THEN** the build uses it, whatever the revision notes

### Requirement: Going back is a new version

The version that came back SHALL be a new revision with the next number and `restoredFrom`. The revisions before it SHALL stay, so that the command can go forward again in the same way. When the instance runs in that version already, no revision SHALL be added.

#### Scenario: Back and forward

- **WHEN** the command goes from 2 to 1 and then to 2
- **THEN** the list holds 1, 2, 3 with `restoredFrom` 1, and 4 with `restoredFrom` 2

#### Scenario: There already

- **WHEN** the newest revision has the module, version and values of the one that was asked for
- **THEN** the command applies it, waits until it is healthy, adds no revision and exits 0

### Requirement: The command waits until the app is healthy

After the apply the command SHALL wait until every applied object is healthy, bounded by `--timeout` (default 5m). Then it SHALL note that the revision was seen healthy and exit 0. When the time is up, the version SHALL stay and the command SHALL exit 1 and name what is not healthy.

#### Scenario: Healthy

- **WHEN** every object becomes healthy in time
- **THEN** the command exits 0, and the new revision has `healthyAt`

#### Scenario: Not healthy in time

- **WHEN** a Deployment does not become ready
- **THEN** the command exits 1 and names it, and the instance keeps the version that came back

### Requirement: The command says where it goes and what it did

Before the first write the command SHALL name the revision that runs, the one it goes to, its version, when it was applied and whether it was seen healthy, and SHALL say that the contents of disks do not go back. Afterwards it SHALL count the objects that changed, were created and were deleted, and name the new revision. Messages SHALL go to standard error, and SHALL NOT hold a value of a setting.

#### Scenario: One object changed

- **WHEN** the two versions differ in one Deployment
- **THEN** the output says that one object changed, none was created and none deleted

#### Scenario: A version that was not seen healthy

- **WHEN** the revision that is asked for has no `healthyAt`
- **THEN** the command says so and goes on

#### Scenario: Something stops it in the middle

- **WHEN** the cluster refuses an object midway, or the command is interrupted after its first object
- **THEN** it exits 1, and the message names `opm instance rollback` with the same revision as the command that finishes it, and not an apply of files

### Requirement: The command is refused before any change

The command SHALL change nothing and exit 5 when there is no such instance or no such revision, naming the revisions that there are. It SHALL change nothing and exit 2 when the controller looks after the instance, when the definition of ModuleInstance has no `status.revisions`, or when the CLI is older than the controller. When the newest revision is another one at the time of the apply than when the command read the record, it SHALL change nothing and exit 1.

#### Scenario: No such revision

- **WHEN** the list holds 2 to 5 and 1 is asked for
- **THEN** the command exits 5, names 2 to 5 and changes nothing

#### Scenario: Not a number

- **WHEN** the revision is `two`, 0 or -1
- **THEN** the command exits 1 and reads nothing from the cluster

#### Scenario: An instance of the controller

- **WHEN** `spec.owner` is `controller` or absent
- **THEN** the command exits 2 and changes nothing

#### Scenario: Somebody applies while the command builds

- **WHEN** another command adds a revision between the read of the record and the apply
- **THEN** the command says so, changes nothing and exits 1

### Requirement: The dry run changes nothing

With `--dry-run` the command SHALL name the revisions, ask the cluster about every object as the dry run of `opm instance apply` does, list what would be deleted, and write nothing.

#### Scenario: A dry run

- **WHEN** `--dry-run` is given
- **THEN** no object, no field of the record and no revision changes, and the command exits 0
