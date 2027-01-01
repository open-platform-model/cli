## ADDED Requirements

### Requirement: The prune keeps a resource that is marked to stay

The prune of `opm instance apply` and `opm module apply` SHALL NOT delete a stale resource of the instance whose live annotation `opmodel.dev/keep` is there with another value than `false`, also not a PersistentVolumeClaim with `--delete-data`. The written inventory SHALL NOT hold it, so no later apply or delete of the instance deletes it, also not after the mark was taken off.

#### Scenario: Marked and unmarked resource that left the module

- **WHEN** a new version no longer renders a marked Secret and an unmarked Secret
- **THEN** the marked Secret SHALL still exist, be listed as `kept` and not be in the written inventory
- **AND** the other SHALL be deleted, and the command SHALL exit 0

#### Scenario: The mark is taken off later

- **WHEN** a marked Secret left the inventory, the mark is then removed and the same version is applied again
- **THEN** the Secret SHALL still exist

#### Scenario: Marked claim without delete-data

- **WHEN** a stale PersistentVolumeClaim is marked and `--delete-data` is not set
- **THEN** it SHALL be listed once as `kept`, `--delete-data` SHALL NOT be offered for it, and the written inventory SHALL NOT hold it

#### Scenario: Marked claim with delete-data

- **WHEN** a stale PersistentVolumeClaim is marked and `--delete-data` is set
- **THEN** it SHALL still exist, be listed as `kept`, and the written inventory SHALL NOT hold it

#### Scenario: The mark is taken off while the apply runs

- **WHEN** a stale claim is marked at its first read, `--delete-data` is not set, and the mark is gone afterwards
- **THEN** the claim SHALL NOT be deleted

### Requirement: The prune lists a marked resource as kept

A stale resource that its mark keeps SHALL be listed with the status `kept`, at the informational level, with the reason that it is marked and no longer tracked. It SHALL NOT fail the apply. The dry run SHALL list the same resources as `kept`.

#### Scenario: Dry run

- **WHEN** `--dry-run` runs with a stale set that holds a marked Secret
- **THEN** the Secret SHALL be listed as `kept`, and not as `would prune` or `would keep`

### Requirement: A marked resource stays the instance's own

A resource that only its mark holds SHALL count as the instance's own wherever the CLI asks whose a resource is. With `--no-prune` the written inventory SHALL hold it. A kept resource in the inventory SHALL get the current identity when the identity of the instance changed.

#### Scenario: No-prune records a marked resource

- **WHEN** a stale Secret and a stale Namespace of the instance are marked and `--no-prune` is set
- **THEN** the written inventory SHALL hold both

#### Scenario: The identity changes

- **WHEN** an apply under a new identity with `--no-prune` keeps a marked Secret that carries the earlier identity
- **THEN** the Secret SHALL carry the new identity afterwards and keep its mark

## MODIFIED Requirements

### Requirement: --no-prune flag skips pruning

The `--no-prune` flag SHALL skip the pruning step entirely. Stale resources SHALL remain on the cluster. The inventory record SHALL be written with the current resource set and with every stale resource that is still in the cluster and still the instance's, so that a later apply without the flag prunes it unless something keeps it, and a delete judges it the same way.

#### Scenario: No-prune leaves stale resources

- **WHEN** the stale set contains 2 resources
- **AND** `--no-prune` is set
- **THEN** no stale resources SHALL be deleted
- **AND** the inventory SHALL be written with the current entries and the 2 stale entries
- **AND** the line about them SHALL say that a later apply prunes those that nothing keeps

#### Scenario: An object that another tool took over is not recorded

- **WHEN** a stale resource is now managed by another tool or belongs to another instance and `--no-prune` is set
- **THEN** the record SHALL NOT hold it

### Requirement: A stale PersistentVolumeClaim is kept unless `--delete-data` is set

The prune of `opm instance apply` and `opm module apply` SHALL NOT delete a stale `PersistentVolumeClaim` of the core API group unless `--delete-data` is set. A claim that no mark holds SHALL then stay in the written inventory, so that an apply with `--delete-data` removes it. With `--delete-data`, a stale claim SHALL be pruned like any other stale resource and SHALL leave the inventory.

#### Scenario: Delete-data prunes the claim

- **WHEN** the stale set contains a PersistentVolumeClaim
- **AND** `--delete-data` is set
- **THEN** the PersistentVolumeClaim SHALL be deleted
- **AND** the written inventory SHALL NOT hold it

#### Scenario: A later apply with the flag removes a claim kept earlier

- **WHEN** an apply kept a stale PersistentVolumeClaim
- **AND** the next apply of the same render runs with `--delete-data`
- **THEN** the claim SHALL be in the stale set of that apply and SHALL be deleted

#### Scenario: Empty render with force keeps claims

- **WHEN** the render produces 0 resources, `--force` is set and `--delete-data` is not
- **AND** the previous inventory holds a ConfigMap and a PersistentVolumeClaim
- **THEN** the ConfigMap SHALL be pruned and the PersistentVolumeClaim SHALL be kept

### Requirement: The verdict is not asked for a kept claim

A stale `PersistentVolumeClaim` that is kept for lack of `--delete-data` SHALL NOT be judged by the prune; with `--delete-data` it SHALL be judged like any other stale resource. The dry-run prune preview SHALL ask the same verdict with the same identity and SHALL send no delete ("The dry-run preview asks the real prune's verdict and sends no write").

#### Scenario: Kept claim is not judged

- **WHEN** the stale set holds a PersistentVolumeClaim without the mark `opmodel.dev/keep` and `--delete-data` is not set
- **THEN** the claim SHALL be listed as `kept` and SHALL stay in the written inventory

### Requirement: A resource that fails the verdict is left behind and not kept

A resource that fails the delete verdict the CLI shares with the controller SHALL NOT be deleted: it SHALL be listed as `left behind` with the reason, or as `kept` when only its mark holds it, SHALL NOT count as a failure, and SHALL NOT be kept in the written inventory. The stale set stays every recorded resource the render no longer names. Source: enhancement 0012 ("The stale set is component-blind, and the inventory digest hashes a canonical field encoding").

#### Scenario: Stale name taken by a user's object

- **WHEN** the stale set holds ConfigMap `old`
- **AND** the live ConfigMap `old` carries no OPM managed-by label
- **THEN** the ConfigMap SHALL NOT be deleted
- **AND** the output SHALL list it as `left behind` with the reason that OPM does not manage it
- **AND** the written inventory SHALL NOT hold it
- **AND** the command SHALL exit 0

### Requirement: The dry-run preview lists a resource the verdict leaves in place on its own line

In a dry run, a stale resource the delete verdict leaves in place SHALL NOT be listed as `would prune`. It SHALL be listed on its own line with the reason, which names the owner: as `would keep` when the live object is not managed by OPM or belongs to another instance, and as `would let go` when another instance is adopting it. One that only its mark holds SHALL be listed as `kept`. No such line SHALL change the exit code.

#### Scenario: Preview keeps what the instance does not own

- **WHEN** `opm instance apply --dry-run` runs with a stale ConfigMap whose live object carries no OPM managed-by label
- **THEN** the output SHALL list the ConfigMap as `would keep` with the reason that it is not managed by OPM
- **AND** the output SHALL NOT list it as `would prune`
- **AND** the command SHALL exit 0 when nothing else fails

#### Scenario: Preview names the owning instance

- **WHEN** `opm instance apply --dry-run` runs with a stale ConfigMap whose live object carries another instance's UUID label
- **THEN** the output SHALL list the ConfigMap as `would keep` with a reason that names that instance's UUID
