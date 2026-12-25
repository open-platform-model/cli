## ADDED Requirements

### Requirement: A delete waits for the controller to take the instance over

When a controller-owned instance has `spec.prune`, a non-empty inventory and no `opmodel.dev/cleanup` finalizer, `opm instance delete` SHALL say that it waits and SHALL wait, bounded by `--timeout`, for the finalizer before it deletes the `ModuleInstance`. When the finalizer does not come it SHALL refuse with exit code 2 and change nothing. A dry run SHALL say that the delete would wait.

#### Scenario: The controller never takes over

- **WHEN** the finalizer is still missing when the wait ends
- **THEN** the `ModuleInstance` is kept and the command says that nothing was deleted

#### Scenario: The controller takes over during the wait

- **WHEN** the finalizer appears within the time limit
- **THEN** the command deletes the `ModuleInstance` and waits for the cleanup

### Requirement: The closing line of a controller delete counts only what is gone

After the `ModuleInstance` is gone the CLI SHALL read the tracked resources. It SHALL count as pruned only those that the read does not find, and SHALL list each other one as left, terminating or not checkable.

#### Scenario: A tracked resource is still there

- **WHEN** one tracked resource can still be read after the cleanup
- **THEN** the command does not report it as pruned and lists it

### Requirement: A thin-editor apply refuses what the flags forbid

For a controller-owned instance with `spec.prune`, `opm instance apply` and `opm module apply` SHALL, before the spec is written and on a dry run, refuse `--no-prune` with exit code 2 and name `spec.prune`, and refuse a render of nothing over a non-empty inventory without `--force`. Every apply flag SHALL be honoured, refused or warned about; `--platform` SHALL draw a warning that the controller renders with the Platform of the cluster.

#### Scenario: No-prune under spec.prune

- **WHEN** `--no-prune` is set and `spec.prune` of the instance is true
- **THEN** the command exits 2 and writes nothing

#### Scenario: Empty render without force

- **WHEN** the values render no object, the inventory is not empty, `spec.prune` is true and `--force` is not set
- **THEN** the command fails and writes nothing

### Requirement: The dry run of a thin-editor apply lists what the controller removes

The dry run SHALL list the tracked resources that the render no longer holds, and say of each whether the controller removes it, keeps it or leaves it behind, by `spec.prune` and `spec.dataPolicy`.

#### Scenario: Dry run with stale resources

- **WHEN** a tracked ConfigMap is not in the render and `spec.prune` is true
- **THEN** the dry run lists it as one the controller would remove
