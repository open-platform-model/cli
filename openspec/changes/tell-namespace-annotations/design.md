## Context

`Record.Prune` holds `spec.prune` and is read in the delete, the diff and the apply of an app the controller owns. The controller now decides from `spec.prune`, the annotation of the namespace and its own launch parameter, and reports the result as `status.prune` with `value`, `from` (`Spec`, `Namespace`, `Default`) and, for a value that is not allowed, `message`. An older controller has no such field.

## Research & Decisions

### Where the answer comes from
**Context**: `opm` cannot see the launch parameter of the controller.
**Options considered**:
1. Read `spec.prune` and the annotation, and guess the parameter. It can be wrong.
2. Read `status.prune`, and `spec.prune` when it is absent.
**Decision**: Option 2. `Record.Prune` becomes the value that counts, so each reader follows it, and the record says in words what decided.

### When the controller has not looked yet
**Context**: Between a change of the record and the reconcile of it, `status.prune` can be old. `metadata.generation` and `status.observedGeneration` show that.
**Decision**: The delete then says that the controller may delete the objects, and handles it as a delete that removes them: it waits for the controller to take over, and it reports what is left by reading it. `spec.prune: false` is always a no, so it is believed at once.
**Rationale**: The careful sentence before something that cannot be undone. A change of the annotation changes no generation, so the delete compares the annotation with the report, and reads both again after the answer to its question. A change of the default of the controller shows nowhere until the controller has reported it: for those seconds the closing lines, which read the cluster, are right and the promise before them can be wrong. `instance diff` and the apply have no careful sentence of that kind, so they take the answer the controller will most likely reach, and a yes when that cannot be told: `--no-prune` is then refused rather than ignored.

### Warnings, not refusals
**Decision**: For an app the CLI owns, `opm` names the annotation and goes on.
**Rationale**: Somebody who types a command has decided. They only have to know.

### Reading the Namespace
**Decision**: One `get` of the Namespace for each command, and a second one right before a delete that is to leave the resources running. Any failure gives no warning and no error; the reason goes to the debug log.
**Rationale**: Many users may not read Namespaces, and a warning is no reason to stop. `opm controller install` applies through the same workflow, so it warns as well when its own namespace is suspended.

### After a suspended apply
**Context**: An apply of an app the controller owns writes the record and waits. A suspended controller answers `Ready=False/Suspended`, and the command exits 1 today.
**Decision**: It stays so. The warning before it says why.

## Data flow

```text
apply, delete --get Namespace--> SuspendMark, PruneMark (library) --> warning on standard error
delete, diff, apply (controller-owned) --> Record.Prune, Record.PruneReason() <-- status.prune, else spec.prune
```

## Seam map

Settled by the agent. `RecordFromCluster`: a record read through the fake cluster of the unit tests. `CommandOutput`: the text and the error of a command run against the fake cluster.

## Interface sheet

Settled by the agent. No command, flag or structured output changes. A delete exits 2, the code of the other refusals, when its answer changed. Messages go to standard error.

## Libraries

Settled by the agent. No new one. The library of OPM moves to the version that has `labels.SuspendMark` and `labels.PruneMark`.

## Docs

Settled by the agent. The help of `instance delete`, `instance apply` and `module apply`.
