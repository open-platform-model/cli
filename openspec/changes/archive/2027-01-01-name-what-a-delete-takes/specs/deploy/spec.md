## ADDED Requirements

### Requirement: The question names the objects that are marked to stay

The question of `opm instance delete` SHALL name, before it asks, each tracked object that the delete keeps because of its `opmodel.dev/keep` annotation, by kind, namespace and name. It SHALL decide that with the verdict that the delete asks. It SHALL NOT list a marked claim among the claims that `--delete-data` deletes.

#### Scenario: A marked object is named

- **WHEN** a tracked `Cluster` `club/guestbook-db` carries `opmodel.dev/keep=true` and the delete asks
- **THEN** the lines before the question name `Cluster/club/guestbook-db` under `Marked to stay`

#### Scenario: Nothing is marked and nothing goes along

- **WHEN** no tracked object is marked and no claim belongs to one of them
- **THEN** the question is asked without a line about marks or disk claims, but for `--delete-data`

### Requirement: The question names the disk claims that go with a deleted object

The question SHALL name each `PersistentVolumeClaim` that belongs directly, by an owner reference with the same UID, to an object that the delete removes, with that owner. It SHALL look in each namespace that holds such an object. It SHALL NOT name a claim that `--delete-data` already lists. It SHALL NOT say that nothing else is lost.

#### Scenario: A claim of a deleted database

- **WHEN** the claim `club/guestbook-db-1` is not tracked and belongs to the tracked `Cluster` `club/guestbook-db`, which is not marked
- **THEN** the lines before the question name `club/guestbook-db-1` and `Cluster/club/guestbook-db`

#### Scenario: The owner is marked

- **WHEN** the same `Cluster` is marked
- **THEN** the claim is not named

#### Scenario: A tracked or marked claim goes along

- **WHEN** a claim that the instance tracks, marked or not, belongs to an object that is deleted
- **THEN** it is named as one that goes too, and not as one that stays

#### Scenario: A new object under the name of the owner

- **WHEN** a claim names an owner with another UID than the tracked object has
- **THEN** the claim is not named

#### Scenario: Nothing would be deleted

- **WHEN** every tracked object stays
- **THEN** the command does not list the claims

### Requirement: A claim with several owners is named by what stays

A claim with several owners SHALL be named when the delete removes one of them and no other owner is an object of the instance that stays. When another owner is not an object of the instance, the line of the claim SHALL say that it also belongs to that object and stays as long as that is there.

#### Scenario: Another owner in the instance stays

- **WHEN** a claim belongs to two tracked objects and one of them is marked
- **THEN** the claim is not named

#### Scenario: Another owner outside the instance

- **WHEN** a claim belongs to a deleted object and to the `Backup` `nightly`, which the instance does not track
- **THEN** its line says `also belongs to Backup/nightly, and stays as long as that is there`

### Requirement: The question gives the command that marks the owner

For each object that takes a claim along, the question SHALL print the `kubectl annotate` command that sets `opmodel.dev/keep=true` on it, with the resource name the cluster serves. The text SHALL say to answer n and to run the delete again.

#### Scenario: The command for the owner

- **WHEN** a claim goes with the `Cluster` `club/guestbook-db`
- **THEN** the lines hold `kubectl annotate clusters.postgresql.cnpg.io guestbook-db -n club opmodel.dev/keep=true`

#### Scenario: Two claims of one owner

- **WHEN** two claims belong to one deleted object
- **THEN** both claims are named and the command is printed once

### Requirement: The question says when the disk claims cannot be read

When the claims of a namespace cannot be listed, the lines SHALL say so, name the namespace and the reason, and the question SHALL be asked all the same. The claims found in other namespaces SHALL still be named. The failed read SHALL NOT change the exit code.

#### Scenario: No right to list claims

- **WHEN** the user may not list `persistentvolumeclaims` in `club`
- **THEN** the lines say that opm cannot tell which disk claims in `club` go too, the question is asked, and after `y` the delete runs and exits 0

### Requirement: A run without a question prints the same lines as warnings

With `--yes`, and with `--dry-run`, `opm instance delete` SHALL NOT ask. It SHALL print the lines that the question would print as warnings and go on. The text SHALL NOT tell the user to answer. The line about a controller that is older than the mark SHALL be printed here only when a tracked object is marked or a claim goes along.

#### Scenario: Delete with yes

- **WHEN** a claim goes with a deleted object and `--yes` is set
- **THEN** a warning names the claim, the owner and the command, and the delete runs

#### Scenario: Dry run

- **WHEN** the same delete runs with `--dry-run`
- **THEN** the same warnings are printed and nothing is deleted

#### Scenario: An older controller and a claim that goes along

- **WHEN** the controller does not know the mark, nothing is marked, a claim goes along and `--dry-run` is set
- **THEN** the warnings name the claim, and say to upgrade the controller or to set `spec.prune` to false

#### Scenario: No warning without a cause

- **WHEN** nothing is marked, no claim goes along and `--yes` is set
- **THEN** no such warning is printed

### Requirement: The question for a controller that is older than the mark says so

For a controller-managed instance with `spec.prune` set, the command SHALL compare the MAJOR.MINOR of `status.controllerVersion` of the `Platform` with the first version that knows the mark. When it is older, the lines SHALL name the version, SHALL say that this controller deletes marked objects too and what to do, SHALL NOT say that an object stays because of its mark, and SHALL NOT print the command that marks an object.

#### Scenario: An older controller

- **WHEN** the `Platform` reports the controller `1.6.0` and a tracked object is marked
- **THEN** the lines say that the controller `1.6.0` does not know `opmodel.dev/keep` and deletes marked objects too, and name the upgrade and `spec.prune`
- **AND** the object is not named as one that stays, and a claim that belongs to it is named as one that goes too

#### Scenario: Prune is not set

- **WHEN** `spec.prune` of a controller-managed instance is not set
- **THEN** the lines name no controller version, no marked object and no claim, because nothing is deleted

### Requirement: The marked objects that an older controller deletes are named

When a controller that is older than the mark manages the instance, the lines SHALL name each marked object that it deletes, by kind, namespace and name, under `Marked, but this controller deletes them`. A marked claim that this controller keeps in any case SHALL NOT be named there.

#### Scenario: A marked Secret and a marked claim

- **WHEN** the controller is `1.6.0`, a tracked Secret and a tracked claim are marked, and `spec.dataPolicy` keeps the claims
- **THEN** the lines name the Secret there, and not the claim

### Requirement: What the controller deletes is said without the marked objects

When the lines name objects that are marked to stay, the prompt of a controller-managed instance with `spec.prune` set and the last line of its dry run SHALL say that the controller does not delete them, with their number. When the version of the controller is unknown, they SHALL say from which version on a controller keeps them.

#### Scenario: A marked claim and the data policy Delete

- **WHEN** the controller knows the mark, `spec.dataPolicy` is `Delete`, and two of three tracked objects are marked, one of them a claim
- **THEN** the prompt says that the controller deletes its tracked resources, but not the 2 marked to stay
- **AND** the dry run says that it would prune the 3 tracked resources, but not the 2 marked to stay

### Requirement: The question does not guess the version of the controller

When the version of the controller cannot be read or is no version, the lines SHALL NOT say that the controller is too old. When an object is marked, they SHALL name the version from which a controller keeps it, and that an older one deletes it and the claims that belong to it. The same note SHALL follow the command that marks an owner.

#### Scenario: The Platform cannot be read

- **WHEN** the user may not read the `Platform` and a tracked object is marked
- **THEN** the lines name the object and say that a controller older than the first version that knows the mark deletes it, and its disk claims with it

#### Scenario: The Platform cannot be read and nothing is marked

- **WHEN** the user may not read the `Platform` no tracked object is marked and no claim goes along
- **THEN** no line speaks of the version of the controller

### Requirement: The closing text of a controller-managed delete names a marked object as kept

After the delete of a controller-managed instance with `spec.prune` set, a marked object that is still there and is not being deleted SHALL be listed as `= kept` without a warning, with the command that deletes it. A marked claim SHALL be listed there too, and not among the claims that `spec.dataPolicy` keeps.

#### Scenario: The controller kept a marked object

- **WHEN** the controller finished its cleanup and a marked `Cluster` is still there
- **THEN** its line is `= kept`, and the closing text holds the `kubectl delete` command for it

### Requirement: A claim that goes with its owner is not reported as kept

When `opm instance delete` of a CLI-owned instance deletes the last owner of a tracked claim that it does not delete itself, its output SHALL list the claim as deleted, with that owner, and SHALL NOT count it as kept. A dry run SHALL list it as one that would be deleted. When an object could not be deleted, the claim SHALL be listed as before. With `--wait` the command SHALL wait for the claim too.

#### Scenario: A tracked claim of a deleted database

- **WHEN** a tracked claim, marked or not, belongs to a tracked `Cluster` that the delete removes
- **THEN** its line says that it is deleted and names the `Cluster`, and no `= kept` line names it

## MODIFIED Requirements

### Requirement: The prompt names the claims that delete-data deletes

When `--delete-data` is set, the instance is CLI-owned and the delete removes at least one live tracked PersistentVolumeClaim, the confirmation prompt SHALL name every claim that the delete removes by namespace and name and SHALL say that the data on them is deleted. A claim that is marked to stay is not removed.

#### Scenario: Prompt lists the claims

- **WHEN** running `opm instance delete jellyfin -n media --delete-data` without `--yes`
- **AND** the inventory tracks the claims `config` and `media` in namespace `media`
- **THEN** the prompt SHALL name `media/config` and `media/media`
- **AND** the prompt SHALL say that their data is deleted

### Requirement: Without delete-data the prompt says PersistentVolumeClaims are kept

Without `--delete-data` the prompt for a CLI-owned instance SHALL say that the PersistentVolumeClaims it tracks are kept. When one of them goes with its deleted owner, the prompt SHALL say that the other ones are kept.

#### Scenario: Prompt without delete-data

- **WHEN** running `opm instance delete jellyfin -n media` without `--yes`
- **THEN** the prompt SHALL say that the PersistentVolumeClaims it tracks are kept

### Requirement: A controller-managed delete that may have kept claims does not claim a full prune

When the delete of a controller-managed instance with `spec.prune` set completes, its inventory tracked at least one PersistentVolumeClaim, its `spec.dataPolicy` is not `Delete` and the installed `ModuleInstance` CRD has `spec.dataPolicy` or has no schema that can be read, the closing output SHALL NOT say that every tracked resource was pruned and SHALL NOT say that the claims are still in the cluster. Only a marked claim that was read after the delete is listed as `= kept`.

#### Scenario: No claim of a full prune and no claim of claims in the cluster

- **WHEN** the delete of a controller-managed instance with `spec.prune` set completes, its inventory tracked at least one unmarked PersistentVolumeClaim, its `spec.dataPolicy` is not `Delete` and the installed `ModuleInstance` CRD has `spec.dataPolicy` or has no schema that can be read
- **THEN** the closing output SHALL NOT say that every tracked resource was pruned and SHALL NOT say that the claims are still in the cluster

### Requirement: The closing output of a controller-managed delete that may have kept claims names them

When the delete of a controller-managed instance with `spec.prune` set completes, its `spec.dataPolicy` is not `Delete` and the installed `ModuleInstance` CRD has `spec.dataPolicy` or no schema that can be read, the closing output SHALL name each tracked claim that is not listed as kept by its mark, SHALL say that a controller with `spec.dataPolicy` keeps them and that a controller older than its CRDs deleted them, and SHALL print the `kubectl delete pvc` command for each.

#### Scenario: Controller-managed delete that may have kept claims closes without claiming either outcome

- **WHEN** `opm instance delete --yes` completes for a controller-managed instance whose `spec.prune` is true, whose `spec.dataPolicy` is absent and whose inventory tracks the unmarked PersistentVolumeClaim `data` in namespace `apps`
- **AND** the installed `ModuleInstance` CRD has `spec.dataPolicy`
- **THEN** the closing output SHALL NOT say that the controller pruned every tracked resource
- **AND** it SHALL NOT say that the claim is still in the cluster
- **AND** it SHALL name the claim and carry `kubectl delete pvc data -n apps`
- **AND** it SHALL say that a controller older than its CRDs deleted the claim

### Requirement: The prompt for a controller-managed instance with prune set and no claim says nothing about claims

For a controller-managed instance the prompt SHALL be the same with or without `--delete-data`, and SHALL say that the instance is controller-managed and what the controller does. When `spec.prune` is set and the inventory tracks no PersistentVolumeClaim, it SHALL say that the controller deletes the tracked resources and SHALL say nothing about tracked PersistentVolumeClaims. The lines about a claim that goes with a deleted object stand apart.

#### Scenario: Prompt for an instance that tracks no claim

- **WHEN** the `spec.prune` of a controller-managed instance is true and its inventory tracks no PersistentVolumeClaim
- **THEN** the prompt SHALL say that the controller deletes its tracked resources
- **AND** the prompt SHALL NOT mention PersistentVolumeClaims, when no claim belongs to a tracked object
