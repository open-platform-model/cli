## ADDED Requirements

### Requirement: Instance delete keeps a resource that is marked to stay

`opm instance delete` of a CLI-owned instance SHALL NOT delete a tracked resource of the instance whose live annotation `opmodel.dev/keep` is there with another value than `false`, also not with `--delete-data`. The mark SHALL be judged after the ownership of the resource.

#### Scenario: Marked resource stays

- **WHEN** an instance tracks a marked Secret and an unmarked Secret, and `opm instance delete --yes` runs
- **THEN** the marked Secret SHALL still exist and be listed as `kept`, and the other SHALL be deleted
- **AND** the record SHALL be deleted and the command SHALL exit 0
- **AND** the output SHALL NOT say `left behind` and SHALL hold no warning about the marked Secret

#### Scenario: Marked resource of another instance

- **WHEN** a marked resource carries the identity of another instance
- **THEN** it SHALL be listed as `left behind` with the reason that it belongs to another instance

#### Scenario: The value false

- **WHEN** the annotation of a tracked resource is `false`
- **THEN** the resource SHALL be deleted

#### Scenario: Marked claim with delete-data

- **WHEN** a tracked PersistentVolumeClaim is marked and `opm instance delete --yes --delete-data` runs
- **THEN** the claim SHALL still exist and be listed as `kept`

### Requirement: A marked resource is listed as kept and does not fail the delete

`opm instance delete` SHALL list a resource that its mark keeps on its own line with the status `kept`, at the informational level, in the dry run and in the real run. It SHALL NOT count as left behind or as a failure: the other resources and the `ModuleInstance` record SHALL be deleted, and the command SHALL exit 0.

#### Scenario: Dry run

- **WHEN** `opm instance delete --dry-run` runs for an instance with a marked resource
- **THEN** it SHALL list the resource as `kept` and SHALL NOT count it as a resource that would be deleted

### Requirement: The closing output of a delete names the command for each marked resource

After a real run that kept marked resources, `opm instance delete` SHALL state how many were kept and that OPM no longer tracks them, and SHALL print for each the `kubectl delete` command with the resource name and API group that the cluster serves its kind as. A marked PersistentVolumeClaim SHALL be named there and not among the claims that `--delete-data` would delete. When the delete had a failure, the record is kept and this text SHALL NOT be printed.

#### Scenario: Custom resource

- **WHEN** a delete kept the marked `Cluster` `guestbook-db` of the group `postgresql.cnpg.io` in the namespace `club`
- **THEN** the closing output SHALL hold `kubectl delete clusters.postgresql.cnpg.io guestbook-db -n club`

#### Scenario: Marked and unmarked claim

- **WHEN** a delete without `--delete-data` kept one marked claim and one unmarked claim
- **THEN** each SHALL be named once, and `--delete-data` SHALL be offered for the unmarked one only

## MODIFIED Requirements

### Requirement: The closing output counts the kept claims and names the command that deletes them

`opm instance delete` of a CLI-owned instance SHALL NOT delete a tracked `PersistentVolumeClaim` of the core API group unless `--delete-data` is set. For the claims that `--delete-data` would have deleted, the closing output SHALL state how many were kept, SHALL print for each kept claim the `kubectl delete pvc` command that deletes it, and SHALL name `--delete-data`.

#### Scenario: The closing output names the claims kept

- **WHEN** `opm instance delete` of a CLI-owned instance keeps a claim
- **THEN** the closing output SHALL state how many claims were kept, SHALL print for each kept claim the `kubectl delete pvc` command that deletes it, and SHALL name `--delete-data`

### Requirement: With --delete-data a tracked claim is deleted under the live-ownership check

`opm instance delete` of a CLI-owned instance SHALL NOT delete a tracked `PersistentVolumeClaim` of the core API group unless `--delete-data` is set. With `--delete-data`, a tracked claim SHALL be deleted under the same live-ownership check as every other tracked resource, unless it is marked to stay ("Instance delete keeps a resource that is marked to stay").

#### Scenario: Delete-data deletes the claim

- **WHEN** running `opm instance delete --yes --delete-data` for the same instance
- **THEN** the Deployment and the PersistentVolumeClaim SHALL be deleted
- **AND** the output SHALL list no resource with the status `kept`
