## Purpose

Defines the stale resource pruning behavior for `opm mod apply`. When a module is updated, resources that existed in the previous inventory but are absent from the current render are automatically pruned. Pruning is gated behind safety checks and can be disabled with `--no-prune`.

## Requirements

### Requirement: Stale resource detection

After rendering and before apply, the system SHALL compute the stale set with the library's `opm/k8s/inventory.StaleSet`: every previous inventory entry that no current entry is the same object as, comparing group, kind, namespace and name only. The component and the API version SHALL NOT count, so an object that moved to another component or another API version of its group is never stale. Resources in the stale set are candidates for pruning. Source: enhancement 0012 (stale set).

#### Scenario: Resource removed from module

- **WHEN** the previous inventory contains entries [A, B, C] and the current render produces [A, B]
- **THEN** entry C SHALL appear in the stale set

#### Scenario: Resource renamed in module

- **WHEN** the previous inventory contains `Service/old-name` and the current render produces `Service/new-name`
- **THEN** `Service/old-name` SHALL appear in the stale set
- **AND** `Service/new-name` SHALL NOT appear in the stale set

#### Scenario: First-time apply has empty stale set

- **WHEN** there is no previous inventory (first-time apply)
- **THEN** the stale set SHALL be empty

#### Scenario: Idempotent re-apply has empty stale set

- **WHEN** the previous inventory entries are identical to the current render entries
- **THEN** the stale set SHALL be empty

#### Scenario: Component renamed without resource change is not stale

- **WHEN** the previous inventory has `Deployment/my-app` under component `web`
- **AND** the current render has `Deployment/my-app` under component `frontend`
- **THEN** `Deployment/my-app` SHALL NOT appear in the stale set
- **AND** the resource SHALL NOT be deleted

#### Scenario: Removal under a renamed component stays stale

- **WHEN** the previous inventory has `Deployment/old-app` under component `web`
- **AND** the current render does not contain `Deployment/old-app` under any component
- **THEN** `Deployment/old-app` SHALL appear in the stale set

### Requirement: Empty render safety gate

If the current render produces zero resources and the previous inventory is non-empty, the apply SHALL fail with an error unless `--force` is provided. This prevents accidental deletion of all resources due to a misconfigured module.

#### Scenario: Empty render without --force

- **WHEN** the render produces 0 resources
- **AND** the previous inventory has 5 entries
- **AND** `--force` is not set
- **THEN** the command SHALL fail with an error message indicating that all resources would be pruned

#### Scenario: Empty render with --force

- **WHEN** the render produces 0 resources
- **AND** the previous inventory has 5 entries
- **AND** `--force` is set
- **THEN** all 5 previous resources SHALL be pruned after apply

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

### Requirement: --max-history flag caps change history

The `--max-history` flag SHALL control the maximum number of change entries retained in the inventory. The default SHALL be 10. After writing a new change, entries exceeding the limit SHALL be pruned from the tail of the index.

#### Scenario: Default max-history

- **WHEN** `--max-history` is not specified
- **THEN** the maximum history SHALL be 10

#### Scenario: Custom max-history

- **WHEN** the user specifies `--max-history=5`
- **THEN** the inventory SHALL retain at most 5 change entries

### Requirement: Stale resources are deleted in reverse weight order after a successful apply

After all rendered resources have been successfully applied, stale resources SHALL be deleted in reverse weight order (highest weight first: custom resources before CRDs). Deletion SHALL treat 404 as success (resource already gone). A stale `PersistentVolumeClaim` in the core API group SHALL be pruned only with `--delete-data` (see "A stale PersistentVolumeClaim is kept unless `--delete-data` is set").

#### Scenario: Stale resources deleted in reverse weight order

- **WHEN** the stale set contains a Deployment (weight 100) and a ConfigMap (weight 15)
- **THEN** the Deployment SHALL be deleted before the ConfigMap

#### Scenario: Already-deleted stale resource

- **WHEN** a stale resource no longer exists on the cluster
- **THEN** the prune operation SHALL treat the 404 as success

### Requirement: A Namespace and a CustomResourceDefinition are never pruned

A `Namespace` in the core API group and a `CustomResourceDefinition` in the `apiextensions.k8s.io` group SHALL never be pruned, with no flag to override this: deleting a Namespace deletes everything inside it, and deleting a CRD deletes every custom resource of its kind in the cluster. Every stale resource of a protected kind SHALL be reported as left behind, one line per resource naming its kind, namespace and name with the status `left behind`.

#### Scenario: Namespace excluded from pruning

- **WHEN** the stale set contains a Namespace resource
- **THEN** the Namespace SHALL NOT be pruned

#### Scenario: CRD excluded from pruning

- **WHEN** the stale set contains a `CustomResourceDefinition` in the `apiextensions.k8s.io` group
- **THEN** the CRD SHALL NOT be deleted
- **AND** the other stale resources SHALL still be pruned

#### Scenario: Protected stale resources are reported as left behind

- **WHEN** the stale set contains a Namespace and a CRD
- **THEN** the apply output SHALL list both with the status `left behind`
- **AND** the apply SHALL NOT fail because of them

#### Scenario: Same kind name in another group is not protected

- **WHEN** the stale set contains a resource of kind `Namespace` whose API group is not the core group
- **THEN** that resource SHALL be pruned like any other stale resource

### Requirement: A failed read of the instance record stops the apply before any change

When the read of the instance's `ModuleInstance` record fails with any error other than NotFound, `opm instance apply` and `opm module apply` SHALL stop with an error and SHALL NOT treat the failed read as a first install: they SHALL NOT apply any resource, prune, or write the record. This SHALL hold for a dry run too, which SHALL NOT print a preview made without the record. The error SHALL say that the apply stopped before any change, and the command SHALL have changed nothing.

#### Scenario: Read error on a real apply

- **WHEN** `opm instance apply` runs and the `ModuleInstance` read fails with an internal server error
- **THEN** the command SHALL exit 1 with an error naming the instance and the read error
- **AND** no rendered resource SHALL be applied
- **AND** no `ModuleInstance` spec or status SHALL be written

#### Scenario: Read error on a dry run

- **WHEN** `opm instance apply --dry-run` runs and the `ModuleInstance` read fails with an internal server error
- **THEN** the command SHALL exit with an error
- **AND** it SHALL NOT print a dry-run summary

### Requirement: A failed record read names its cause

When the read of the instance's `ModuleInstance` record fails with any error other than NotFound, `opm instance apply` and `opm module apply` SHALL stop with an error. The error SHALL name the instance and its namespace, carry the cause of the failed read, and tell the user to check access to the record and run the command again.

#### Scenario: A failed record read names the instance and its cause

- **WHEN** the read of the instance's `ModuleInstance` record fails with any error other than NotFound
- **THEN** the error SHALL name the instance and its namespace, carry the cause of the failed read, and tell the user to check access to the record and run the command again

### Requirement: A failed record read exits by the answer of the API server

When the read of the instance's `ModuleInstance` record fails with any error other than NotFound, `opm instance apply` and `opm module apply` SHALL stop with an error. The exit code SHALL be 4 when the API server denied the read (Forbidden or Unauthorized), 3 when it answered with a server timeout or service unavailable or the cluster sent no response, and 1 for any other failure. A NotFound answer SHALL still mean that no record exists.

#### Scenario: Read denied

- **WHEN** `opm instance apply` runs and the `ModuleInstance` read fails with Forbidden
- **THEN** the command SHALL exit 4
- **AND** no rendered resource SHALL be applied

#### Scenario: Missing record is still a first install

- **WHEN** `opm instance apply` runs and the `ModuleInstance` read answers NotFound
- **THEN** the apply SHALL proceed as a first-time apply

### Requirement: A missing namespace is not read for an instance record

With `--create-namespace` and a missing namespace the record SHALL NOT be read at all: none can exist there.

#### Scenario: A missing namespace is not read for a record

- **WHEN** `opm instance apply --create-namespace` runs for an instance whose namespace does not exist
- **THEN** the command SHALL NOT read the `ModuleInstance` record
- **AND** the apply SHALL proceed as a first-time apply

### Requirement: Controller install does not say nothing changed after its CRD step

`opm controller install` SHALL NOT say that nothing was changed when the read of the instance's `ModuleInstance` record fails after the install applied its CustomResourceDefinitions.

#### Scenario: Read denied inside controller install after its CRD step

- **WHEN** `opm controller install` has applied its CustomResourceDefinitions and the `ModuleInstance` read of its instance apply fails with Forbidden
- **THEN** the error SHALL name the record and the read error
- **AND** it SHALL NOT say that the apply stopped before any change

### Requirement: A failed stale delete is kept in the record and fails the command

When the delete of a stale resource fails with any error other than NotFound, the system SHALL go on to the remaining stale resources, and SHALL then write the inventory record with the current entries plus every stale entry it failed to delete, so the record still tracks each object that is still in the cluster. A stale resource that was deleted, or that was already gone, SHALL NOT be kept in the record. The command SHALL exit 1 and SHALL NOT print the success line.

#### Scenario: Delete denied for one stale resource

- **WHEN** the stale set holds ConfigMaps `a` and `b`
- **AND** the delete of `a` fails with Forbidden and the delete of `b` succeeds
- **THEN** the written inventory SHALL hold the current entries and the entry of `a`
- **AND** it SHALL NOT hold the entry of `b`
- **AND** the output SHALL name ConfigMap `a` with the delete error
- **AND** the command SHALL exit 1 without the success line

### Requirement: A failed stale delete is reported and pruned again on the next apply

When the delete of a stale resource fails with any error other than NotFound, the output SHALL name each such resource by kind, namespace and name with its delete error, and SHALL say that the next apply retries the prune. On the next apply a kept entry SHALL be stale again and SHALL be pruned again.

#### Scenario: Next apply retries the prune

- **WHEN** a previous apply kept the entry of a stale resource it failed to delete
- **AND** the next apply renders the same resources
- **THEN** that entry SHALL appear in the stale set again

### Requirement: The apply flow reads, checks and applies before it prunes

The apply flow SHALL follow this sequence: (1) render resources, (2) compute manifest digest, (3) compute change ID, (4) read previous inventory, and stop if the record cannot be read, (5a) compute stale set, (5b) run the ownership guard over every rendered resource, on a first install and on every later apply, and stop before any write if it refuses, (6) apply via SSA every rendered resource the guard did not let go.

#### Scenario: First-time apply

- **WHEN** a module is applied for the first time
- **THEN** the system SHALL render, compute digest and change ID, find no inventory, run the ownership guard, apply resources, skip pruning (empty stale set), and write a new inventory record

#### Scenario: The guard runs on a later apply

- **WHEN** a module is applied for an instance that has a record
- **THEN** the ownership guard SHALL run before any rendered resource is applied

### Requirement: The apply flow prunes only after every apply succeeded

After the steps of "The apply flow reads, checks and applies before it prunes", the apply flow SHALL follow this sequence: (7a) if all applied successfully, prune the stale resources the delete verdict allows, judged with the instance identity the record held, (7b) if any apply failed, record what was applied and exit with an error, (8) write the record ("The apply flow writes the record last"), (9) exit with an error if a delete of 7a failed.

#### Scenario: Normal apply with pruning

- **WHEN** a module is applied with changes from a previous apply
- **THEN** the system SHALL render, compute digest and change ID, read inventory, compute stale, run the ownership guard, apply resources, prune stale, and write inventory in order

### Requirement: No step of the apply flow filters the stale set

No step of the apply flow SHALL filter the stale set after it is computed: the stale set is already component-blind.

#### Scenario: The stale set is not filtered after it is computed

- **WHEN** the apply flow has computed the stale set
- **THEN** no step SHALL filter the stale set after it is computed

### Requirement: The apply flow writes the record last

After step (7) of the apply flow, the apply SHALL (8) write the inventory record, with every stale entry that step 7a failed to delete kept in it, without any resource the guard let go, and with the instance identity of this render. (Requirement: The apply flow prunes only after every apply succeeded)

#### Scenario: Record write follows a failed prune

- **WHEN** a module is applied and a stale resource fails to delete
- **THEN** the system SHALL still write the inventory record, with the failed entry kept
- **AND** the command SHALL exit with an error after the write

#### Scenario: The record takes the new identity after the prune

- **WHEN** a module is applied whose rendered instance identity differs from the identity in the record
- **THEN** the system SHALL prune the stale resources judged with the identity the record held
- **AND** only then SHALL it write the record with the rendered identity

### Requirement: The dry-run preview asks the real prune's verdict and sends no write

When `--dry-run` is set and pruning is enabled, the apply SHALL read each stale resource a real apply would try to prune and SHALL ask the same delete verdict, with the same instance identity, as the real prune ("Prune takes the delete decision from the ownership verdict"). The preview SHALL send no delete and no other write.

#### Scenario: Preview lets go of an adopted resource

- **WHEN** `opm instance apply --dry-run` runs with a stale ConfigMap whose live `opmodel.dev/adopt` annotation names another instance
- **THEN** the output SHALL list the ConfigMap as `would let go` with a reason that names that instance's UUID
- **AND** no delete SHALL be sent

### Requirement: The dry-run preview lists the resources a real prune would delete or leave behind

When `--dry-run` is set and pruning is enabled, the apply SHALL list each stale resource the delete verdict allows a real apply to delete with the status `would prune`, and SHALL list separately each stale resource of a protected kind (core `Namespace`, `apiextensions.k8s.io` `CustomResourceDefinition`) with the status `left behind`. The preview SHALL use the same protected-kind rule as the real prune.

#### Scenario: Preview separates pruned and left-behind resources

- **WHEN** `opm instance apply --dry-run` runs with a stale set holding a ConfigMap, a Namespace and a CRD
- **THEN** the output SHALL list the ConfigMap as `would prune`
- **AND** the output SHALL list the Namespace and the CRD as `left behind`
- **AND** nothing SHALL be deleted

### Requirement: The dry-run preview lists a PersistentVolumeClaim a real prune would keep

When `--dry-run` is set and pruning is enabled, the apply SHALL list separately each stale core `PersistentVolumeClaim` that a real apply with the same flags would keep, with the status `kept`. The preview SHALL use the same `--delete-data` rule as the real prune, so no stale resource is listed as `would prune` that a real apply with the same flags leaves in the cluster.

#### Scenario: Preview lists a claim as kept

- **WHEN** `opm instance apply --dry-run` runs with a stale set holding a ConfigMap and a PersistentVolumeClaim
- **THEN** the output SHALL list the ConfigMap as `would prune` and the claim as `kept`

#### Scenario: Preview with delete-data lists a claim as pruned

- **WHEN** `opm instance apply --dry-run --delete-data` runs with a stale set holding a PersistentVolumeClaim
- **THEN** the output SHALL list the claim as `would prune`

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

### Requirement: The dry-run preview lists no resource that is gone and flags one it cannot read

In a dry run, a stale resource that is already gone SHALL be listed on no line. A stale resource whose live read fails with any error other than NotFound SHALL be listed with the status `cannot check` and the read error, and the dry run SHALL exit with the code the real apply exits with after such a failed prune: 1, or the code of a failed API discovery request (4 denied, 3 unavailable).

#### Scenario: Preview leaves out a stale resource that is gone

- **WHEN** `opm instance apply --dry-run` runs with a stale ConfigMap that no longer exists in the cluster
- **THEN** the output SHALL list it on no `would prune` line

#### Scenario: Preview cannot read a stale resource

- **WHEN** `opm instance apply --dry-run` runs and the read of a stale ConfigMap fails with Forbidden
- **THEN** the output SHALL list the ConfigMap as `cannot check` with the read error
- **AND** the command SHALL exit 1

### Requirement: `--no-prune` turns the dry-run prune preview off

With `--no-prune`, none of the lists SHALL be printed and no stale resource SHALL be read for a verdict. (Requirements: The dry-run preview lists the resources a real prune would delete or leave behind; The dry-run preview lists a PersistentVolumeClaim a real prune would keep; The dry-run preview lists a resource the verdict leaves in place on its own line; The dry-run preview lists no resource that is gone and flags one it cannot read)

#### Scenario: No-prune dry run lists nothing

- **WHEN** `opm instance apply --dry-run --no-prune` runs with a non-empty stale set
- **THEN** the output SHALL list no `would prune` and no `left behind` lines

### Requirement: A first install over OPM-managed resources prints one warning

On a first-time apply (no `ModuleInstance` record), when one or more rendered resources already exist in the cluster with an OPM managed-by label, `opm instance apply` and `opm module apply` SHALL print one warning on the log stream before any rendered resource is applied. The warning SHALL give the number of such resources and the number of rendered resources. A resource that its `opmodel.dev/keep` annotation keeps SHALL NOT count as such a resource.

#### Scenario: Existing managed resources on a first install

- **WHEN** `opm instance apply` runs for an instance with no `ModuleInstance` record
- **AND** two of its three rendered resources already exist with the OPM managed-by label
- **THEN** the command SHALL print one warning that names 2 of 3 resources, the missing record and the Secret `opm.<name>.<id>`
- **AND** the warning SHALL NOT name `v1.0.0-beta.10`
- **AND** the apply SHALL go on and exit 0 when it succeeds

### Requirement: The first-install warning says what the apply does and does not stop it

The warning SHALL say that the instance has no `ModuleInstance` record, that an apply updates those resources in place and records them, and that it prunes nothing. The warning SHALL NOT change the exit code and SHALL NOT stop the apply. (Requirement: A first install over OPM-managed resources prints one warning)

#### Scenario: First-install warning content and effect

- **WHEN** `opm instance apply` prints the first-install warning
- **THEN** the warning SHALL say that the instance has no `ModuleInstance` record, that an apply updates those resources in place and records them, and that it prunes nothing
- **AND** the warning SHALL NOT change the exit code and SHALL NOT stop the apply

### Requirement: The warning of a dry run names the release to apply with first

A dry run SHALL print the warning too, when its ownership guard refuses nothing ("A dry run previews each refusal of the guard"): a dry run that previews a refusal stops there, as the real run does, and prints no such warning. The dry-run warning SHALL name the release to apply with first (`v1.0.0-beta.10`) when an older release recorded the instance in a Secret. (Requirement: A first install over OPM-managed resources prints one warning)

#### Scenario: Dry run warns before anything is written

- **WHEN** `opm instance apply --dry-run` runs for an instance with no `ModuleInstance` record
- **AND** two of its three rendered resources already exist with the OPM managed-by label
- **THEN** the command SHALL print one warning that names 2 of 3 resources and the release `v1.0.0-beta.10`
- **AND** no record SHALL be written

#### Scenario: Dry run that previews a refusal prints no warning

- **WHEN** `opm instance apply --dry-run` runs for an instance with no `ModuleInstance` record
- **AND** a rendered resource exists without OPM labels
- **THEN** the dry run SHALL print the `would refuse` line of that resource and SHALL print no such warning

### Requirement: The warning of a real run names the Secret and not an older release

The warning of a real run SHALL NOT send the user to the release to apply with first (`v1.0.0-beta.10`), because the run writes the record and that release then deletes the Secret without reading it. It SHALL name the Secret (`opm.<name>.<id>`), SHALL say to keep it and not to apply with an older release, and SHALL name the docs page that describes the cleanup. (Requirement: A first install over OPM-managed resources prints one warning)

#### Scenario: Real-run warning names the Secret

- **WHEN** `opm instance apply` prints the first-install warning in a real run
- **THEN** the warning SHALL name the Secret `opm.<name>.<id>`, SHALL say to keep it and not to apply with an older release, and SHALL name the docs page that describes the cleanup

### Requirement: The first-install warning is not printed when it does not apply

The apply SHALL print no such warning when no rendered resource exists yet, or when the instance has a record. `opm controller install` SHALL NOT print it: install applies the render's CustomResourceDefinitions itself before the instance apply, so a fresh install always finds them. (Requirement: A first install over OPM-managed resources prints one warning)

#### Scenario: Controller install prints no warning

- **WHEN** `opm controller install` runs on a cluster with no controller
- **THEN** the command SHALL print no such warning

#### Scenario: Clean first install prints no warning

- **WHEN** `opm instance apply` runs for an instance with no `ModuleInstance` record
- **AND** none of its rendered resources exists
- **THEN** the command SHALL print no such warning

#### Scenario: Instance with a record prints no warning

- **WHEN** `opm instance apply` runs for an instance that has a `ModuleInstance` record
- **THEN** the command SHALL print no such warning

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

### Requirement: A kept PersistentVolumeClaim is listed at the informational level and does not fail the apply

Each kept claim SHALL be listed on its own line, naming its kind, namespace and name with the status `kept`, at the informational log level and never as a warning or an error; one more line SHALL say how many claims were kept and name `--delete-data`. A kept claim SHALL NOT fail the apply: the exit code SHALL be 0 and the success line SHALL print.

#### Scenario: Stale claim is kept and stays in the inventory

- **WHEN** the stale set contains a ConfigMap and a PersistentVolumeClaim
- **AND** `--delete-data` is not set
- **THEN** the ConfigMap SHALL be deleted and the PersistentVolumeClaim SHALL NOT be deleted
- **AND** the written inventory SHALL hold the current entries and the PersistentVolumeClaim
- **AND** the output SHALL list the claim with the status `kept`
- **AND** the command SHALL exit 0

### Requirement: A stale PersistentVolumeClaim that is gone is not kept

A stale claim that is no longer in the cluster (its read answers NotFound) SHALL NOT be kept: it SHALL NOT be listed, and it SHALL leave the written inventory without `--delete-data`, as an already-deleted stale resource does. A stale claim whose read fails in any other way SHALL be kept.

#### Scenario: Stale claim that is already gone

- **WHEN** the stale set contains a PersistentVolumeClaim that is no longer in the cluster
- **AND** `--delete-data` is not set
- **THEN** the output SHALL NOT list that claim as `kept`
- **AND** the written inventory SHALL NOT hold it

#### Scenario: Stale claim that cannot be read

- **WHEN** the read of a stale PersistentVolumeClaim fails with an error other than NotFound
- **AND** `--delete-data` is not set
- **THEN** the claim SHALL be listed as `kept` and SHALL stay in the written inventory

### Requirement: `--delete-data` and `--no-prune` exclude each other

`--delete-data` and `--no-prune` SHALL exclude each other: both together SHALL be a usage error.

#### Scenario: Delete-data with no-prune

- **WHEN** `opm instance apply --no-prune --delete-data` is run
- **THEN** the process SHALL exit 1 and standard error SHALL name both flags

### Requirement: `--delete-data` on a controller-managed instance only warns

The prune of `opm instance apply` and `opm module apply`: on a controller-managed instance `--delete-data` SHALL NOT change what the controller does and SHALL NOT fail the command: the command SHALL print a warning that says so, names `spec.dataPolicy` of the `ModuleInstance` as the setting that a controller with that field obeys for PersistentVolumeClaims, and says that an older controller deletes them.

#### Scenario: Delete-data on a controller-managed instance

- **WHEN** `opm instance apply --delete-data` or `opm module apply --delete-data` runs for a controller-managed instance
- **THEN** the command SHALL print a warning that `--delete-data` does not change what the controller does
- **AND** the warning SHALL name `spec.dataPolicy` and say that an older controller deletes PersistentVolumeClaims
- **AND** the apply SHALL go on as without the flag

### Requirement: Prune takes the delete decision from the ownership verdict

Before the prune deletes a stale resource, it SHALL read the live object and take the decision to delete it from the delete verdict the CLI shares with the controller. The prune SHALL delete the resource only when the live object carries an OPM managed-by label and its `module-instance.opmodel.dev/uuid` label does not name an instance other than the recorded one. Source: enhancement 0012 ("The library owns the whole deletion sequence but only the per-object verdict and the order for apply").

#### Scenario: Stale resource now owned by another instance

- **WHEN** the live object of a stale resource carries a `module-instance.opmodel.dev/uuid` that is not the recorded identity
- **THEN** the resource SHALL NOT be deleted and SHALL be listed as `left behind`

### Requirement: The prune does not delete a stale resource adopted by another instance

The prune SHALL NOT delete a resource whose live `opmodel.dev/adopt` annotation names an instance other than the recorded one. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: Stale resource adopted by another instance

- **WHEN** the live object of a stale resource carries `opmodel.dev/adopt` with another instance's UUID
- **THEN** the resource SHALL NOT be deleted and SHALL be listed as `left behind`

### Requirement: The verdict is asked with the identity stored in the instance record

The delete verdict the CLI shares with the controller SHALL be asked with the instance identity stored in the instance's `ModuleInstance` record (`status.instanceUUID`), which is the identity that applied the stale resources, also when the identity of the current render differs from it. An object with no UUID label SHALL be judged without the UUID comparison, and so SHALL every object when the record holds no identity.

#### Scenario: Stale object that carries neither identity

- **WHEN** the rendered identity differs from the identity in the record
- **AND** the live object of a stale resource carries a UUID label equal to neither
- **THEN** the resource SHALL NOT be deleted and SHALL be listed as `left behind`

### Requirement: A resource that fails the verdict is left behind and not kept

A resource that fails the delete verdict the CLI shares with the controller SHALL NOT be deleted: it SHALL be listed as `left behind` with the reason, or as `kept` when only its mark holds it, SHALL NOT count as a failure, and SHALL NOT be kept in the written inventory. The stale set stays every recorded resource the render no longer names. Source: enhancement 0012 ("The stale set is component-blind, and the inventory digest hashes a canonical field encoding").

#### Scenario: Stale name taken by a user's object

- **WHEN** the stale set holds ConfigMap `old`
- **AND** the live ConfigMap `old` carries no OPM managed-by label
- **THEN** the ConfigMap SHALL NOT be deleted
- **AND** the output SHALL list it as `left behind` with the reason that OPM does not manage it
- **AND** the written inventory SHALL NOT hold it
- **AND** the command SHALL exit 0

### Requirement: The prune still deletes under the recorded identity after the identity changes

An instance's identity derives from its module's path without the major version, the instance name and the namespace. The record is found by name and namespace, so within one record the identity changes only when the module's path changes. On the first apply after such a change the prune SHALL still delete the stale resources the instance owned under the recorded identity, and the record SHALL take the rendered identity only in the write that follows the prune.

#### Scenario: Stale object after the instance identity changed

- **WHEN** the module of an instance moved to a new path, so the rendered identity differs from the identity in the record
- **AND** the stale set holds a ConfigMap whose live `module-instance.opmodel.dev/uuid` label is the recorded identity
- **THEN** the ConfigMap SHALL be deleted
- **AND** the written record SHALL hold the rendered identity and SHALL NOT hold the ConfigMap

### Requirement: Each prune delete carries a UID precondition

Each delete SHALL carry a precondition on the UID of the object that was read, so that an object deleted and created again under the same name since the read is not deleted. A delete the API server refuses on that precondition SHALL count as a failed delete of that resource ("A failed stale delete is kept in the record and fails the command").

#### Scenario: Owned stale resource is deleted with a UID precondition

- **WHEN** the live object of a stale resource carries an OPM managed-by label and the recorded identity
- **THEN** the delete request SHALL carry a precondition on that object's UID

#### Scenario: Object replaced between the read and the delete

- **WHEN** the API server refuses the delete of a stale resource because the UID precondition does not match
- **THEN** the resource SHALL NOT be reported as pruned
- **AND** its entry SHALL stay in the written inventory
- **AND** the command SHALL exit 1 without the success line

### Requirement: A failed live read counts as a failed delete

A live read that fails with any error other than NotFound SHALL count as a failed delete of that resource ("A failed stale delete is kept in the record and fails the command"). (Requirement: Prune takes the delete decision from the ownership verdict)

#### Scenario: Live read denied

- **WHEN** the live read of a stale resource fails with Forbidden
- **THEN** the resource SHALL NOT be deleted
- **AND** its entry SHALL stay in the written inventory
- **AND** the command SHALL exit 1 without the success line

### Requirement: The verdict is not asked for a kept claim

A stale `PersistentVolumeClaim` that is kept for lack of `--delete-data` SHALL NOT be judged by the prune; with `--delete-data` it SHALL be judged like any other stale resource. The dry-run prune preview SHALL ask the same verdict with the same identity and SHALL send no delete ("The dry-run preview asks the real prune's verdict and sends no write").

#### Scenario: Kept claim is not judged

- **WHEN** the stale set holds a PersistentVolumeClaim without the mark `opmodel.dev/keep` and `--delete-data` is not set
- **THEN** the claim SHALL be listed as `kept` and SHALL stay in the written inventory

### Requirement: A resource adopted by another instance is not applied and does not fail the apply

When the instance's UUID is known and the live `opmodel.dev/adopt` annotation of a rendered resource names another instance, the apply SHALL NOT apply that resource and SHALL NOT fail because of it. This SHALL hold for a resource the instance's record lists, and for an OPM-managed resource the record does not list that carries no UUID label, this instance's UUID or the UUID its annotation names.

#### Scenario: Recorded resource handed to another instance

- **WHEN** `opm instance apply` runs for an instance whose record lists ConfigMap `settings`
- **AND** the live ConfigMap carries `opmodel.dev/adopt` with another instance's UUID
- **THEN** the ConfigMap SHALL NOT be applied and SHALL NOT be deleted
- **AND** the output SHALL warn that the instance drops it from its inventory
- **AND** the written inventory SHALL NOT hold the ConfigMap
- **AND** the command SHALL exit 0 when the other resources apply

#### Scenario: The instance does not take the resource back

- **WHEN** a later apply of the same instance renders ConfigMap `settings` again
- **AND** the live ConfigMap carries the adopting instance's UUID in both its adopt annotation and its UUID label
- **THEN** the ConfigMap SHALL NOT be applied, and the command SHALL NOT fail because of it

### Requirement: The apply warns about a resource let go and writes the inventory without it

For a resource let go, the apply SHALL print one warning that names the resource and the adopting instance and says how to take the resource back, SHALL apply the other rendered resources, and SHALL write the inventory without that resource. The apply SHALL NOT prune or otherwise delete it.

#### Scenario: Annotating the resource back reverses the hand-over

- **WHEN** the adopt annotation of ConfigMap `settings` is set to the first instance's UUID
- **AND** the first instance is applied
- **THEN** the ConfigMap SHALL be applied and recorded in its inventory

### Requirement: A dry run skips a resource adopted by another instance

A dry run SHALL NOT send such a resource to the server either: in place of the warning it SHALL print one line that names the resource with the status `would skip` and the same text, and it SHALL NOT fail because of it. (Requirements: A resource adopted by another instance is not applied and does not fail the apply; The apply warns about a resource let go and writes the inventory without it)

#### Scenario: Dry run skips an adopted resource

- **WHEN** `opm instance apply --dry-run` runs and the live adopt annotation of rendered ConfigMap `settings` names another instance
- **THEN** the output SHALL list the ConfigMap as `would skip` with a reason that names the adopting instance
- **AND** the ConfigMap SHALL NOT be sent to the server
- **AND** the command SHALL exit 0 when the other resources pass

### Requirement: A real apply that lets go of every rendered resource says that nothing was applied

When every rendered resource is let go, so that the apply applies nothing, the real apply SHALL print, after the warnings and the inventory write, one closing line that says that nothing was applied because all rendered resources are adopted by another instance, with their number. It SHALL print no success line that says resources were applied or are up to date, and SHALL keep exit 0.

#### Scenario: Every rendered resource is adopted elsewhere

- **WHEN** `opm instance apply` runs and the live adopt annotation of each rendered resource names another instance
- **THEN** no rendered resource SHALL be applied or deleted
- **AND** the output SHALL hold one line that says that nothing was applied because all rendered resources are adopted by another instance
- **AND** the inventory SHALL be written without those resources
- **AND** the command SHALL exit 0

### Requirement: A dry run where every rendered resource is let go says that nothing would be applied

A dry run in the same state SHALL print one closing line that says that nothing would be applied, for the same reason. (Requirement: A real apply that lets go of every rendered resource says that nothing was applied)

#### Scenario: Dry run where every rendered resource is adopted elsewhere

- **WHEN** `opm instance apply --dry-run` runs and the live adopt annotation of each rendered resource names another instance
- **THEN** the output SHALL hold one line that says that nothing would be applied
- **AND** the command SHALL exit 0

### Requirement: Controller install refuses a resource adopted by another instance

`opm controller install` is the exception: it SHALL refuse on a rendered resource whose live adopt annotation names another instance (capability `controller-lifecycle`). Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override" and "The stale set is component-blind, and the inventory digest hashes a canonical field encoding").

#### Scenario: Controller install refuses an adopted resource

- **WHEN** `opm controller install` runs and a resource it renders carries `opmodel.dev/adopt` with the UUID of another instance
- **THEN** `opm controller install` SHALL refuse on that resource (capability `controller-lifecycle`)

### Requirement: The prune takes every action from the deletion plan shared with the controller

The prune of `opm instance apply` and `opm module apply` SHALL take every action on a stale resource from the deletion plan the CLI shares with the controller, built from the stale entries the prune may delete and the instance identity stored in the instance's record. That set SHALL NOT hold a `Namespace`, a `CustomResourceDefinition`, or a `PersistentVolumeClaim` that is kept.

#### Scenario: The deletion plan holds only the stale entries the prune may delete

- **WHEN** the stale set holds a `Namespace`, a `CustomResourceDefinition`, a kept `PersistentVolumeClaim` and a ConfigMap
- **THEN** the deletion plan of the prune SHALL NOT hold the `Namespace`, the `CustomResourceDefinition` or the kept `PersistentVolumeClaim`

### Requirement: The prune acts in the plan's order with the plan's propagation and precondition

The prune SHALL read a stale resource, delete it or leave it in place only when the plan names that action as the next one, in descending kind-weight order, and it SHALL send each delete with the propagation policy and the precondition the plan names. Source: enhancement 0012 ("The library owns the whole deletion sequence but only the per-object verdict and the order for apply").

#### Scenario: Stale resources are deleted in the plan's order

- **WHEN** the stale set holds a ConfigMap and a Deployment
- **THEN** the delete request for the Deployment SHALL be sent before the one for the ConfigMap

#### Scenario: Delete carries what the plan names

- **WHEN** the plan names the delete of a stale ConfigMap the instance owns
- **THEN** the delete request SHALL carry Foreground propagation and a precondition on the UID of the object that was read

### Requirement: A failed read or delete does not stop the plan, except a failed discovery request

A resource whose read or delete fails SHALL NOT stop the plan, except that after a failed API discovery request the prune SHALL send no further request and SHALL report that resource and every resource not yet tried as failed with the discovery error.

#### Scenario: One failed delete does not stop the others

- **WHEN** the stale set holds ConfigMaps `a` and `b` and the delete of `a` fails with Forbidden
- **THEN** ConfigMap `b` SHALL still be read and deleted
- **AND** the written inventory SHALL hold the entry of `a` and SHALL NOT hold the entry of `b`

#### Scenario: Failed discovery request stops the requests

- **WHEN** the stale set holds two resources and the API discovery request for the first one's group and version fails with Forbidden
- **THEN** no read and no delete SHALL be sent for the second resource
- **AND** both entries SHALL stay in the written inventory
- **AND** the command SHALL exit 4

### Requirement: A stale resource counts as pruned when its delete is accepted

A stale resource SHALL count as pruned when the API server accepts its delete request. Which entries stay in the written inventory, the output lines and the exit codes SHALL stay as the other requirements of this capability state them. The dry-run prune preview SHALL NOT be affected. (Requirement: The prune takes every action from the deletion plan shared with the controller)

#### Scenario: Stale resource held by a finalizer

- **WHEN** the delete of a stale ConfigMap is accepted and a finalizer keeps the ConfigMap from disappearing
- **THEN** the resource SHALL count as pruned
- **AND** the written inventory SHALL NOT hold its entry
- **AND** the command SHALL exit 0

### Requirement: The ownership guard judges every apply

On every apply in CLI-executor mode, the first as well as every later one, `opm instance apply` and `opm module apply` SHALL read each rendered resource from the cluster and SHALL take the decision to apply it from the ownership verdict the CLI shares with the controller, asked with the instance identity of the render. A resource that does not exist SHALL pass; a NotFound answer, or a kind the cluster does not serve yet, SHALL mean the resource does not exist.

#### Scenario: Absent resource passes

- **WHEN** the read of a rendered resource answers NotFound
- **THEN** the guard SHALL NOT refuse that resource

### Requirement: The ownership guard refuses an unlisted resource that is foreign or owned by another instance

On every apply in CLI-executor mode, an existing resource that the instance's `ModuleInstance` record does not list SHALL be refused when it carries no OPM managed-by label, or when its `module-instance.opmodel.dev/uuid` label names another instance. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: Foreign resource refused on a later apply

- **WHEN** `opm instance apply` runs for an instance that has a record
- **AND** the render names a resource the record does not list, which exists on the cluster without an OPM managed-by label
- **THEN** the command SHALL exit 1 and SHALL apply no rendered resource

#### Scenario: Resource of another instance refused

- **WHEN** `opm instance apply` runs
- **AND** a rendered resource the record does not list exists with an OPM managed-by label and the `module-instance.opmodel.dev/uuid` of another instance
- **THEN** the command SHALL exit 1 before any change, naming the resource and the other instance's UUID

#### Scenario: Recorded resource is applied whatever its UUID label

- **WHEN** `opm instance apply` runs for an instance whose record lists a rendered resource
- **AND** the live resource carries a UUID label that differs from the instance's and no adopt annotation
- **THEN** the guard SHALL NOT refuse it and the resource SHALL be applied

### Requirement: The ownership guard refuses a terminating resource whether or not the record lists it

On every apply in CLI-executor mode, an existing resource with a `deletionTimestamp` SHALL be refused whether or not the record lists it. The adopt annotation SHALL NOT override the refusal of a terminating resource.

#### Scenario: Terminating resource refused on every apply

- **WHEN** `opm instance apply` runs for an instance whose record lists a rendered resource
- **AND** that resource exists with a `deletionTimestamp`
- **THEN** the command SHALL exit 1 before any change with an error saying the resource is being deleted

#### Scenario: Adopt annotation does not lift the terminating refusal

- **WHEN** a rendered resource has a `deletionTimestamp` and an `opmodel.dev/adopt` annotation holding the instance's UUID
- **THEN** the command SHALL exit 1 before any change

### Requirement: A refused apply fails before its first write and reports every refused resource

When any resource is refused, the apply SHALL fail before its first write, the namespace of `--create-namespace` included, SHALL report every refused resource by kind, namespace and name with the reason, SHALL say that the apply stopped before any change, and SHALL exit 1. Source: enhancement 0012 ("The library owns the whole deletion sequence but only the per-object verdict and the order for apply").

#### Scenario: Every refused resource is reported

- **WHEN** two rendered resources exist without an OPM managed-by label
- **THEN** the output SHALL name both before the command exits 1

#### Scenario: Refusal with create-namespace changes nothing

- **WHEN** `opm instance apply --create-namespace` performs a first-time apply into a missing namespace
- **AND** a rendered cluster-scoped resource exists without an OPM managed-by label
- **THEN** the namespace SHALL NOT have been created
- **AND** the error SHALL say that the apply stopped before any change

### Requirement: A refusal on a first apply explains the earlier identity

When the instance has no record and a resource is refused because it carries another instance's UUID, the refusal SHALL add one line that says what to do when the resources are the instance's own under an earlier identity (its module path, its name or its namespace changed, its record was deleted, or opm v1.0.0-alpha.1 or older recorded it in a Secret): annotate each resource as the refusal shows, with nothing to remove first.

#### Scenario: First install over the instance's own resources under an earlier identity

- **WHEN** `opm instance apply` runs for an instance with no record
- **AND** every rendered resource exists with an OPM managed-by label and one other UUID
- **THEN** the command SHALL exit 1 before any change, naming each resource and the annotation to set
- **AND** the output SHALL say that nothing has to be removed first when the resources are the instance's own

### Requirement: The adopt annotation of this instance lets a resource pass the ownership refusals

The one override SHALL be the adopt annotation: an existing resource whose `opmodel.dev/adopt` annotation holds this instance's UUID SHALL pass the ownership refusals, SHALL be applied and SHALL be recorded in the instance's inventory. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: Adopt annotation lets the instance take a resource

- **WHEN** `opm instance apply` runs and a rendered resource exists without an OPM managed-by label
- **AND** its `opmodel.dev/adopt` annotation holds the instance's UUID
- **THEN** the resource SHALL be applied and recorded in the instance's inventory

### Requirement: The CLI sets no adopt annotation and offers no flag to bypass the guard

The CLI SHALL NOT set the annotation and SHALL offer no flag that sets it or that bypasses the guard. Every ownership refusal SHALL name the annotation and the UUID to set, and SHALL NOT name a flag. (Requirements: The adopt annotation of this instance lets a resource pass the ownership refusals; The ownership guard judges every apply)

#### Scenario: Foreign resource refused on a first apply

- **WHEN** `opm instance apply` runs for an instance with no record
- **AND** a rendered resource already exists on the cluster without an OPM managed-by label
- **THEN** the command SHALL exit 1 before any change, naming the resource
- **AND** the error SHALL name the annotation `opmodel.dev/adopt` and the instance's UUID
- **AND** the error SHALL NOT mention `--force`

### Requirement: An unreadable rendered resource fails the apply before its first write

If a rendered resource cannot be read (the read fails with any error other than NotFound), the apply SHALL fail before its first write: the error SHALL name the resource and carry the read error, and the exit code SHALL be 4 when the API server denied the read (Forbidden or Unauthorized), 3 when it answered with a server timeout or service unavailable, and 1 for any other failure. With `--create-namespace` and a missing namespace, the guard SHALL skip the rendered resources in that namespace.

#### Scenario: Unreadable resource refused on a later apply

- **WHEN** `opm instance apply` runs for an instance that has a record
- **AND** the read of a rendered resource fails with Forbidden
- **THEN** the command SHALL exit 4 with an error naming the resource and the read error
- **AND** no rendered resource SHALL be applied

### Requirement: A dry run previews each refusal of the guard

A dry run SHALL run the same guard, with the same reads, and the same verdict as the real run, and SHALL write nothing. For each resource the real run would refuse, the dry run SHALL print one line that names the resource by kind, namespace and name with the status `would refuse` and the reason of the verdict, which names the owning or adopting instance where there is one and the adopt annotation to set where one lifts the refusal.

#### Scenario: Dry run names the owner of a refused resource

- **WHEN** `opm module apply --dry-run` runs and a rendered resource the record does not list carries another instance's UUID label
- **THEN** the `would refuse` line SHALL name that instance's UUID
- **AND** the command SHALL exit 1

#### Scenario: Dry run lists every refused resource

- **WHEN** `opm instance apply --dry-run` runs and two rendered resources exist without an OPM managed-by label
- **THEN** the output SHALL hold one `would refuse` line for each

#### Scenario: Dry run with nothing to refuse

- **WHEN** `opm instance apply --dry-run` runs and every existing rendered resource is the instance's own
- **THEN** the output SHALL hold no `would refuse` line and the command SHALL exit 0 when nothing else fails

### Requirement: A dry run stops where the real run stops

After the dry run prints the `would refuse` lines, it SHALL stop where the real run stops: it SHALL send no rendered resource to the server, SHALL print no prune preview, and SHALL exit 1, the code of the real refusal, with an error that gives the number of refused resources, says that a real apply would be refused, and says that the dry run changed nothing. On a first apply it SHALL add the same earlier-identity line as the real refusal.

#### Scenario: Dry run previews a refusal and exits 1

- **WHEN** `opm instance apply --dry-run` runs and a rendered resource exists without an OPM managed-by label
- **THEN** the output SHALL list that resource as `would refuse` with the reason and the adopt annotation to set
- **AND** the command SHALL exit 1
- **AND** no rendered resource SHALL be sent to the server and no record SHALL be written

### Requirement: A dry run fails on an unreadable resource as the real run does

When a rendered resource cannot be read, the dry run SHALL fail with the same error and the same exit code (4, 3 or 1) as the real run.

#### Scenario: Dry run with an unreadable resource

- **WHEN** `opm instance apply --dry-run` runs and the read of a rendered resource fails with Forbidden
- **THEN** the command SHALL exit 4 with an error naming the resource and the read error

### Requirement: A dry run of a controller-managed instance does not run the guard

A dry run of a controller-managed instance SHALL NOT run the guard: the controller applies that instance.

#### Scenario: Dry run of a controller-managed instance skips the guard

- **WHEN** `opm instance apply --dry-run` runs for a controller-managed instance
- **THEN** the guard SHALL NOT run, because the controller applies that instance

### Requirement: The guard takes no admission set

The guard SHALL take no admission set: no caller, `opm controller install` included, SHALL lift a refusal for a resource by a proof of where the resource came from. An existing resource SHALL pass only when the record of the instance lists it, when its adopt annotation holds this instance's UUID, or when it carries an OPM managed-by label and no UUID label of another instance.

#### Scenario: Controller install lifts no refusal

- **WHEN** `opm controller install` runs on a cluster with no record of the controller's instance
- **AND** a rendered resource exists without an OPM managed-by label and without an adopt annotation
- **THEN** the guard SHALL refuse that resource as it does for `opm instance apply`

### Requirement: A guard refusal in controller install keeps that command's exit code and wording

When the guard refuses in the check phase of `opm controller install`, the exit code SHALL be that command's apply-guard code (capability `controller-lifecycle`). When it refuses inside that command's instance apply, after the install's writes, the refusal SHALL NOT say that nothing was changed.

#### Scenario: Guard refusal in the check phase of controller install

- **WHEN** the guard refuses in the check phase of `opm controller install`
- **THEN** the exit code SHALL be that command's apply-guard code (capability `controller-lifecycle`)

### Requirement: A failed or interrupted apply prunes nothing and records what it applied

If any resource fails to apply, or the apply is stopped by SIGINT, SIGTERM or a failure after some resources were applied, the system SHALL NOT prune stale resources, SHALL write the inventory record with every entry the record held plus every resource that was applied, and SHALL exit with an error. A resource the guard let go SHALL NOT be in that record.

#### Scenario: Partial apply failure skips prune

- **WHEN** 3 of 5 resources apply successfully and 2 fail
- **THEN** no stale resources SHALL be pruned
- **AND** the inventory record SHALL hold the previous entries and the 3 applied resources
- **AND** the command SHALL exit with an error

#### Scenario: A first apply with a refused object is still deletable

- **WHEN** the first apply of an instance creates two resources and the cluster refuses a third
- **THEN** a record SHALL be written that holds the two resources
- **AND** `opm instance delete` SHALL remove them

#### Scenario: Interrupted apply records what it applied

- **WHEN** SIGINT or SIGTERM arrives while the resources are applied
- **THEN** no further resource SHALL be sent and no resource SHALL be pruned
- **AND** the record SHALL hold what was applied
- **AND** the command SHALL exit with an error that says the apply was interrupted

### Requirement: A signal stops the apply after the request in flight

After SIGINT or SIGTERM, the request in flight SHALL finish, no further resource SHALL be sent, and the record write SHALL be bounded in time. A second signal SHALL end the process at once.

#### Scenario: Nothing is sent after a signal

- **WHEN** SIGTERM arrives while the first of three resources is applied
- **THEN** the other two SHALL NOT be sent

### Requirement: An apply that added nothing writes no record

When an unfinished apply applied nothing that the record does not already say, the record SHALL NOT be written.

#### Scenario: Every resource refused

- **WHEN** the cluster refuses every resource of an apply
- **THEN** the record SHALL NOT be written

### Requirement: The record of an unfinished apply claims no full apply

The record of an apply that did not finish SHALL carry the module reference and the values of that apply, so that a retry or a controller that takes the instance over converges on them. It SHALL write the digests of a last applied render, source and configuration as empty, over any other writer's value, SHALL keep the time of the last full apply, and SHALL list the required contracts of both renders.

#### Scenario: No digest of a render that was not applied in full

- **WHEN** an apply fails on one resource of an instance with a record
- **THEN** the written status SHALL hold an empty `lastAppliedRenderDigest`
- **AND** it SHALL hold the `lastAppliedAt` the record held

### Requirement: A refused object is reported once, with its remedy

Each resource the cluster refuses SHALL be reported on one line, once.

#### Scenario: Refused once

- **WHEN** the cluster refuses one of two resources
- **THEN** the refusal SHALL appear on one line

### Requirement: A missing namespace is one line with its remedy

When the namespace of the refused resources does not exist, one line SHALL say so for all of them and SHALL name the `kubectl create namespace` command, and `--create-namespace` only when it is the namespace of the instance.

#### Scenario: Missing namespace

- **WHEN** every resource is refused because the namespace of the instance does not exist
- **THEN** one line SHALL name the namespace and `--create-namespace`

### Requirement: A change to a fixed field names the field and the command

When the cluster refuses a change to a field that is fixed once the object exists, the line SHALL name the object and the field without the values the API server sends, and SHALL give the `kubectl delete` command, saying for a volume or a claim that data can be lost. For a definition or a namespace it SHALL give no such command and SHALL say what deleting it would delete. The system SHALL NOT delete such an object itself.

#### Scenario: A change to an immutable field

- **WHEN** the cluster answers that a field of a Job is immutable
- **THEN** one line SHALL name the Job, the field and the `kubectl delete` command
- **AND** no resource SHALL be deleted

#### Scenario: A fixed field of a CustomResourceDefinition

- **WHEN** the cluster answers that a field of a CustomResourceDefinition is immutable
- **THEN** the line SHALL NOT give a `kubectl delete` command

### Requirement: The closing line says what the apply did

Each resource a real apply prunes SHALL be listed with the status `pruned`. A successful apply SHALL end with one success line, which SHALL NOT say that the instance is up to date when a resource was pruned, and SHALL count the pruned resources. An apply of an empty render SHALL end with such a line too. A failed apply SHALL end with one line that counts the refused and the applied resources and SHALL NOT say that resources were applied successfully.

#### Scenario: A pruned resource is named and counted

- **WHEN** an apply leaves every rendered resource unchanged and prunes one stale resource
- **THEN** the output SHALL list that resource as `pruned`
- **AND** the success line SHALL count one pruned resource and SHALL NOT say up to date

#### Scenario: A failed apply claims no success

- **WHEN** one of two resources is refused
- **THEN** the closing line SHALL say that 1 of 2 was refused
- **AND** no line SHALL say that resources were applied successfully

### Requirement: A dry run says what would happen

A dry run SHALL word each resource as what would happen: `would create`, `would configure` or `unchanged`, and `would delete` for `opm instance delete --dry-run`.

#### Scenario: A dry run says what would happen

- **WHEN** `opm instance apply --dry-run` runs for a resource that does not exist
- **THEN** the output SHALL list it as `would create`

### Requirement: A record keeps the earlier identity while objects may carry it

When the identity of an instance changed, the record of an unfinished apply, and a record that lists an object the render does not hold, SHALL keep the earlier identity in `status.previousInstanceUUID` beside the current one. Prune and delete SHALL accept both. Whether the CRD has the field SHALL be read from its schema; without it the record keeps the earlier identity alone. A failed write SHALL NOT be retried with one identity less.

#### Scenario: Delete after a failed apply that moved the instance

- **WHEN** an apply under a new identity fails part way and the instance is deleted
- **THEN** the objects of both identities SHALL be deleted

### Requirement: An apply that stops says what was refused and why it stopped

A refused resource SHALL be printed also when the apply then stops on another error. An apply that its deadline stopped SHALL say that it timed out, with the cause.

#### Scenario: Deadline

- **WHEN** the deadline of an apply passes while resources are applied
- **THEN** the closing line SHALL say that the apply timed out

### Requirement: An instance that a ModulePackage installs gets no second owner

Before it writes, and on a dry run, `opm instance apply` and `opm module apply` SHALL look for a `ModulePackage` in the instance namespace whose `status.instanceUUID` is the identity of the render. When there is one the command SHALL exit 2 and name it. When the `ModulePackage` CRD is absent or the caller may not list packages, the apply SHALL go on.

#### Scenario: A package installs the instance

- **WHEN** a `ModulePackage` in the namespace has the identity of the render
- **THEN** the command exits 2, names the package and writes nothing

#### Scenario: Packages cannot be listed

- **WHEN** the list of packages answers Forbidden or NotFound
- **THEN** the apply goes on

### Requirement: A delete leaves an instance that a ModulePackage installs

`opm instance delete` of an instance of the CLI SHALL delete nothing and exit 2 when a `ModulePackage` in the namespace has its identity, name the package and name `kubectl delete moduleinstance`, which removes only the record. A dry run SHALL refuse in the same way.

#### Scenario: Two owners

- **WHEN** a package installs the instance that is deleted
- **THEN** no resource and no record is deleted

### Requirement: An apply removes the Secret keys a server-side apply would leave

Before it applies a Secret, a real apply SHALL remove the data keys that an OPM runtime wrote through `stringData` and that the render no longer holds, and print each. A dry run and `instance diff` SHALL say which keys would go.

#### Scenario: A removed password

- **WHEN** a key written through `stringData` is no longer rendered
- **THEN** the apply removes it and says `removes key`

### Requirement: An apply keeps the replica count it stops rendering

Before it applies a Deployment or StatefulSet that no longer renders `spec.replicas`, a real apply SHALL hand the live count to a separate field manager, without force. When that fails it SHALL NOT apply the object.

#### Scenario: Autoscaling is turned on

- **WHEN** a workload with 5 replicas stops rendering the count
- **THEN** it keeps 5 replicas

### Requirement: Fields the controller applied are the CLI's after a hand-back

When the live object holds fields applied by `opm-controller`, a real apply of the CLI SHALL count them as its own before it applies, so that a field the render no longer holds is removed.

#### Scenario: A key removed after a hand-back

- **WHEN** the controller applied an object, the instance is the CLI's again and a key is no longer rendered
- **THEN** the apply removes the key

### Requirement: A finished task that was cleaned up does not run again

A Job with `ttlSecondsAfterFinished` that the record lists and the cluster no longer has SHALL NOT be created again while the task did not change. `instance status` SHALL show it as `Complete`, for an instance of the CLI.

#### Scenario: Second apply of the same task

- **WHEN** the Job was deleted after it finished and its spec did not change
- **THEN** the apply does not create it

#### Scenario: A task deleted by hand

- **WHEN** a Job without a TTL is gone
- **THEN** the apply creates it

### Requirement: The record holds what was applied of each task

Where the CRD has `status.tasks`, the CLI SHALL record for each Job of the instance the render digest of its identity and spec, after it was created or updated without error, and keep the entry over an apply that did not touch the Job. A Job whose digest is unchanged and whose update the API server refuses SHALL be left as it is and counted as unchanged. Without an entry, the task counts as unchanged when the digest of the whole render is the last applied one.

#### Scenario: A policy rewrote the Job at creation

- **WHEN** the API server refuses the update of a Job whose spec did not change
- **THEN** the Job is not deleted and not run again

### Requirement: A hand-back says what it removes

A dry run and `instance diff` SHALL name each field that a real apply removes only because it takes over what the controller applied.

#### Scenario: A key only the controller's fields still hold

- **WHEN** the controller applied a key that the render no longer holds
- **THEN** both outputs name it

### Requirement: A claim released by the user is left in place

A PersistentVolumeClaim that the record of an instance lists and that no longer carries the instance name label, as the library judges it, SHALL NOT be deleted by a prune or by `instance delete`, also with `--delete-data`.

#### Scenario: Prune with delete-data

- **WHEN** a stale claim has lost the label `module-instance.opmodel.dev/name` and the apply runs with `--delete-data`
- **THEN** the claim stays, is reported as left behind and leaves the record

#### Scenario: What delete says of a released claim

- **WHEN** `instance delete` meets a released claim
- **THEN** its question does not list it among the claims it deletes, and it is not offered as a claim that applying again takes back

#### Scenario: Apply without delete-data

- **WHEN** a stale claim is released and the apply runs without `--delete-data`
- **THEN** it is reported as left behind, `--delete-data` is not offered for it, and it leaves the record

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

### Requirement: A first install takes marked objects back with one short line

When the existing OPM-managed resources of a first-time apply all carry an `opmodel.dev/keep` annotation that keeps them, `opm instance apply` and `opm module apply` SHALL print one short line with their number, that this apply takes them back, and SHALL NOT print the first-install warning. A dry run SHALL word it as what a real apply would do. The line SHALL NOT be a warning.

#### Scenario: Only marked objects are there

- **WHEN** an instance without a record is applied and the two of its three rendered resources that exist are marked
- **THEN** one line says that 2 marked objects are taken back, and the first-install warning is not printed

#### Scenario: Marked objects and others are there

- **WHEN** one of the two existing resources is marked and the other is not
- **THEN** the first-install warning names 1 of 3 resources and the short line is not printed

### Requirement: An apply reports a keep annotation with a value that is not allowed

`opm instance apply` and `opm module apply`, and the dry run of each, SHALL warn once for each applied object whose stored `opmodel.dev/keep` annotation has a value other than `true` and `false`, also when the value was set by hand. The warning SHALL name the object, the value in quotes and the two allowed values, and SHALL say that the object is kept until the value is corrected. The exit code SHALL NOT change.

#### Scenario: The module sets a wrong value

- **WHEN** a rendered Secret carries `opmodel.dev/keep: "yes"`
- **THEN** the apply prints one warning that names the Secret and `"yes"`, and exits 0

#### Scenario: A value set by hand

- **WHEN** a rendered object has no annotation and the live object carries `opmodel.dev/keep=ture`
- **THEN** the apply prints the warning

#### Scenario: Dry run

- **WHEN** the same apply runs with `--dry-run`
- **THEN** it prints the same warning and writes nothing

#### Scenario: Allowed values

- **WHEN** the values are `true` and `false`
- **THEN** no such warning is printed

### Requirement: An apply reports the wrong value of a stale object that it keeps

When the prune, or its preview, keeps a stale object because of its `opmodel.dev/keep` annotation and the value is neither `true` nor `false`, the command SHALL print the same warning for it, once. A failed read of the object SHALL NOT fail the apply.

#### Scenario: A stale object with a wrong value

- **WHEN** a stale Secret and a stale PersistentVolumeClaim carry `opmodel.dev/keep=ture`
- **THEN** both are listed as kept, and one warning is printed for each

### Requirement: An apply leaves a keep mark that was set by hand

When a rendered object sets `opmodel.dev/keep` to another value than the live object, and the live object carries a mark that something other than the CLI or the controller set, `opm instance apply` and `opm module apply` SHALL apply the object without that annotation, so that the mark stays. All other fields of the object SHALL be applied. When the owner of the annotation cannot be read, the mark SHALL count as set by hand.

#### Scenario: Marked with kubectl

- **WHEN** the module sets `false`, a person set `true` with `kubectl annotate --overwrite`, and the instance is applied with a changed value
- **THEN** the changed value is stored, and the annotation still says `true`

#### Scenario: Applied twice

- **WHEN** the same instance is applied a second time
- **THEN** the annotation still says `true`, and the object is listed as unchanged

#### Scenario: The mark of an earlier version of the module

- **WHEN** an earlier version of the module set `true`, nobody else set it, and the new version sets `false`
- **THEN** the annotation says `false` after the apply

#### Scenario: A wrong value of the module

- **WHEN** a person set `true`, a version of the module sets `False`, and the next version sets `false` or leaves the annotation out
- **THEN** the annotation says `true` after each apply, and the apply of `False` reports that value as the one of the module and says that the mark set by hand stays

#### Scenario: The check before the first write

- **WHEN** an admission policy denies an object that carries `false`, the module sets `false` and a person set `true`
- **THEN** the check accepts the object and the apply goes through

#### Scenario: Marked while the apply takes over the fields of the controller

- **WHEN** a person sets `true` after the first read and the write of the apply conflicts with it
- **THEN** the apply reads the object again and leaves the mark

#### Scenario: The object cannot be read

- **WHEN** the module sets `false` and the read of the object fails with anything but "not found"
- **THEN** the apply does not send the object and names it in its error, and a mark in the cluster stays

#### Scenario: An object that the module marks cannot be read

- **WHEN** the module sets `true` and the read of the object fails
- **THEN** the apply does not send the object, so that the mark of the module stays

#### Scenario: Dry run

- **WHEN** the apply runs with `--dry-run` on an object marked by hand that has no other change
- **THEN** the object is listed as unchanged, and nothing is written

#### Scenario: A wrong value set by hand

- **WHEN** the module sets `false` and a person set `ture`
- **THEN** the value stays, and the apply reports it as not allowed

#### Scenario: An object marked by hand that names fields

- **WHEN** a person set `opmodel.dev/keep` to `true` and scaled an object whose annotation `opmodel.dev/unmanaged-fields` names `.spec.replicas`, and the module sets `false` and another number of replicas
- **THEN** the mark and the number of replicas stay after the apply, its dry run and the diff say so, and the other fields are those of the module
