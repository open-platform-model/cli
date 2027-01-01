# namespace-annotations Specification

## Purpose

Defines what `opm` says about the annotations `opmodel.dev/suspend` and `opmodel.dev/prune` of a Namespace, and how it reads what the controller does with the objects of an app.

## Requirements

### Requirement: What decides whether the controller deletes
For a controller-owned instance `opm` SHALL take the answer whether the controller deletes from `status.prune.value`, and from `spec.prune` when `status.prune` is absent. `spec.prune: false` SHALL be a no whatever the status says. Where another requirement speaks of `spec.prune` as set, true or not set, it means this answer. Each message that states it SHALL name what decided: `spec.prune`, the annotation with its namespace, or the default of the controller.

#### Scenario: The annotation protects
- **GIVEN** `spec.prune: true` and `status.prune` with `value: false` and `from: Namespace` in namespace `shop`
- **WHEN** `opm instance delete` asks its question
- **THEN** it SHALL say that the controller leaves the tracked resources running, and name `opmodel.dev/prune` and `shop`

#### Scenario: The default deletes
- **GIVEN** no `spec.prune` and `status.prune` with `value: true` and `from: Default`
- **WHEN** `opm instance delete` asks its question
- **THEN** it SHALL say that the controller deletes the tracked resources, and that its default says so

#### Scenario: A value that is not allowed
- **GIVEN** `status.prune.message` is set
- **WHEN** `opm instance delete` asks its question, runs with `--yes` or runs with `--dry-run`
- **THEN** it SHALL print that message as a warning

#### Scenario: An older controller
- **GIVEN** an instance without `status.prune`, and a CRD that lacks the field or cannot be read
- **WHEN** any of these commands runs
- **THEN** `spec.prune` alone SHALL decide

### Requirement: A change the controller has not seen is told
When `status.prune` is present, `status.observedGeneration` is behind `metadata.generation` and `spec.prune` is not `false`, `opm instance delete` SHALL say that the controller has not looked at the last change yet and may delete the tracked resources. It SHALL then wait and report as for an instance whose resources the controller deletes.

#### Scenario: Spec changed a moment ago
- **GIVEN** `status.prune.value: false` with `from: Default`, and a `spec.prune: true` that the controller has not observed
- **WHEN** `opm instance delete` asks its question
- **THEN** it SHALL say that the controller may delete the tracked resources

#### Scenario: Spec says no
- **GIVEN** `status.prune.value: true` and a `spec.prune: false` that the controller has not observed
- **WHEN** `opm instance delete` asks its question
- **THEN** it SHALL say that the controller leaves the tracked resources running, because `spec.prune` is `false`

### Requirement: An instance the controller has not looked at at all is told
When a controller-owned instance has no `status.prune` and the installed `ModuleInstance` CRD has that field, `opm instance delete` SHALL treat it as a change that the controller has not seen, unless `spec.prune` is `false`.

#### Scenario: Right after the controller was upgraded
- **GIVEN** a CRD with `status.prune`, and an instance without it whose `spec.prune` is not set
- **WHEN** `opm instance delete` asks its question
- **THEN** it SHALL say that the controller may delete the tracked resources

### Requirement: Diff and apply answer before the first report
When such an instance is diffed or applied, the annotation that its Namespace has now and `spec.prune` SHALL decide as for a change that the controller has not seen. When neither says anything, or `spec.prune` is true and the annotation says no, `opm instance diff` and an apply SHALL take it that the controller may delete, and say so.

#### Scenario: No-prune before the first report
- **GIVEN** a CRD with `status.prune`, an instance without it, and a namespace with `opmodel.dev/prune: "true"`
- **WHEN** `opm instance apply` runs with `--no-prune`
- **THEN** it SHALL refuse with exit code 2 and name `opmodel.dev/prune`

#### Scenario: An older controller still runs
- **GIVEN** the same CRD and instance, `spec.prune: true`, and a namespace with `opmodel.dev/prune: "false"`
- **WHEN** `opm instance apply` runs with `--no-prune`
- **THEN** it SHALL refuse with exit code 2 and say that the controller may remove the objects

#### Scenario: Nothing decides yet
- **GIVEN** the same CRD and instance, no annotation and no `spec.prune`
- **WHEN** `opm instance diff` finds an object that the render no longer holds
- **THEN** it SHALL say that the controller may remove it

### Requirement: A changed annotation is told before the controller reports it
When the Namespace can be read and its `opmodel.dev/prune` no longer matches `status.prune`, `opm instance delete` SHALL treat it as a change that the controller has not seen, unless `spec.prune` is `false`.

#### Scenario: Annotation set a moment ago
- **GIVEN** `status.prune.value: false` with `from: Default`, and a namespace with `opmodel.dev/prune: "true"`
- **WHEN** `opm instance delete` asks its question
- **THEN** it SHALL say that the controller may delete the tracked resources

### Requirement: A delete that was to keep the resources stops when that changes
Before `opm instance delete` deletes a controller-owned instance whose resources were to stay, it SHALL read the instance and its Namespace again. When the controller may delete the resources now, it SHALL delete nothing, say so, and exit with code 2.

#### Scenario: Annotation changed while the question was open
- **GIVEN** a question that says that the controller leaves the tracked resources running
- **WHEN** the namespace gets `opmodel.dev/prune: "true"`, and then the answer is yes
- **THEN** the instance SHALL stay, and the command SHALL exit with code 2

### Requirement: Diff and apply take the answer the controller will reach
While the controller has not looked at the last change, `opm instance diff` and an apply SHALL take the answer that it will most likely reach: no while the annotation says no, else yes when `spec.prune` is true or the annotation says yes, else the reported value, and yes when what decided it is gone. When the Namespace can be read, the annotation that it has now SHALL count, also when the controller has not reported it.

#### Scenario: No-prune right after the annotation was set
- **GIVEN** `status.prune.value: false` with `from: Default`, and a namespace with `opmodel.dev/prune: "true"`
- **WHEN** `opm instance apply` runs with `--no-prune`
- **THEN** it SHALL refuse with exit code 2 and name `opmodel.dev/prune`

#### Scenario: No-prune right after spec.prune was set
- **GIVEN** `status.prune.value: false` with `from: Default`, and a `spec.prune: true` that the controller has not observed
- **WHEN** `opm instance apply` runs with `--no-prune`
- **THEN** it SHALL refuse with exit code 2 and name `spec.prune`

### Requirement: An apply in a suspended namespace is warned about
When the Namespace of the instance has an `opmodel.dev/suspend` that suspends, `opm instance apply` and `opm module apply` SHALL warn on standard error before the first write, and on a dry run, and SHALL go on. The warning SHALL name the annotation and the namespace, and SHALL say for a CLI-owned instance that the command changes it all the same, and for a controller-owned one that the controller applies nothing until the annotation is gone.

#### Scenario: App of the CLI
- **WHEN** `opm instance apply` runs for a CLI-owned instance in a suspended namespace
- **THEN** it SHALL warn, and apply

#### Scenario: A controller older than the annotation
- **WHEN** the controller-owned instance has no `status.prune`
- **THEN** the warning SHALL add that a controller older than the annotation applies the change

#### Scenario: App of the controller
- **WHEN** `opm instance apply` runs for a controller-owned instance in a suspended namespace
- **THEN** it SHALL warn, and write the record

#### Scenario: A value that is not allowed
- **WHEN** the value is `ture`
- **THEN** the warning SHALL name the value, and say that only `"true"` and `"false"` are allowed

### Requirement: Removing protected objects is warned about
When an apply of a CLI-owned instance removes objects that the render no longer holds, and `opmodel.dev/prune` on its Namespace says no or has a value that is not allowed, the command SHALL warn on standard error before it removes them, and on a dry run, and SHALL go on.

#### Scenario: An object left the render
- **GIVEN** a namespace with `opmodel.dev/prune: "false"`
- **WHEN** an apply of a CLI-owned instance removes a ConfigMap
- **THEN** it SHALL warn first, name the annotation and the namespace, and remove the ConfigMap

#### Scenario: Nothing to remove
- **WHEN** the apply removes nothing, or runs with `--no-prune`
- **THEN** there SHALL be no such warning

### Requirement: A delete names the annotations that speak against it
Before `opm instance delete` deletes a CLI-owned instance, it SHALL name each annotation of the Namespace that speaks against it: one that suspends, and an `opmodel.dev/prune` that says no or has a value that is not allowed. It SHALL do so in front of its question, and as warnings on standard error with `--yes` or `--dry-run`. It SHALL NOT refuse.

#### Scenario: Both annotations
- **GIVEN** a namespace with `opmodel.dev/suspend: "true"` and `opmodel.dev/prune: "false"`
- **WHEN** `opm instance delete` runs for a CLI-owned instance and the answer is yes
- **THEN** both SHALL be named before the question, and the instance SHALL be deleted

#### Scenario: Without a question
- **WHEN** the same delete runs with `--yes`
- **THEN** both SHALL be named as warnings, and the instance SHALL be deleted

### Requirement: A namespace that cannot be read gives no warning
When the Namespace cannot be read, for example without the right to, the commands SHALL go on with no warning, and the exit code SHALL NOT change.

#### Scenario: No right to read
- **WHEN** the API server answers the read of the Namespace with Forbidden
- **THEN** apply and delete SHALL behave as without the annotations
