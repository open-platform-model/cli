## MODIFIED Requirements

### Requirement: `opm instance delete` of a controller-owned instance reports the outcome that actually occurred and never claims a prune it has not established

Whether the controller removes the workloads is governed by the answer of the capability `namespace-annotations`. When it is no, the controller removes the CR and deliberately orphans the workloads. The CR's disappearance therefore proves the finalizer completed, not that anything was pruned. The CLI SHALL report the outcome that actually occurred and MUST NOT claim a prune it has not established. (Requirement: Controller-owned instance delete hands cleanup to the finalizer)

#### Scenario: Delete without spec.prune reports the orphaning

- **WHEN** `opm instance delete` removes a controller-owned instance whose `spec.prune` is unset
- **THEN** the CLI SHALL report that the resources were left running, and name the remedy
- **AND** SHALL NOT report that any resource was pruned

#### Scenario: The annotation kept them

- **WHEN** `opm instance delete` removes a controller-owned instance with `spec.prune: true` whose namespace has `opmodel.dev/prune: "false"`
- **THEN** the remedy SHALL be the annotation, and not `spec.prune`

#### Scenario: The resources are gone all the same

- **GIVEN** a delete that was to leave the resources running
- **WHEN** the ModuleInstance is gone and a tracked resource is gone or being deleted
- **THEN** the CLI SHALL say how many are gone or going
- **AND** SHALL NOT say that they were left running

### Requirement: A thin-editor apply refuses what the flags forbid

For a controller-owned instance whose objects the controller deletes, `opm instance apply` and `opm module apply` SHALL, before the spec is written and on a dry run, refuse `--no-prune` with exit code 2 and name what decided, and refuse a render of nothing over a non-empty inventory without `--force`. Every apply flag SHALL be honoured, refused or warned about; `--platform` SHALL draw a warning that the controller renders with the Platform of the cluster.

#### Scenario: No-prune under spec.prune

- **WHEN** `--no-prune` is set and `spec.prune` of the instance is true
- **THEN** the command exits 2 and writes nothing

#### Scenario: Empty render without force

- **WHEN** the values render no object, the inventory is not empty, `spec.prune` is true and `--force` is not set
- **THEN** the command fails and writes nothing

### Requirement: The dry run of a thin-editor apply lists what the controller removes

The dry run SHALL list the tracked resources that the render no longer holds, and say of each whether the controller removes it, keeps it or leaves it behind, by the answer of the capability `namespace-annotations` and `spec.dataPolicy`, and name what decided.

#### Scenario: Dry run with stale resources

- **WHEN** a tracked ConfigMap is not in the render and `spec.prune` is true
- **THEN** the dry run lists it as one the controller would remove
