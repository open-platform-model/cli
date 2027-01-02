# Design

## Context

`render.FromRecord` builds an instance from its record. `render.FileOnlyFields` names what one build has and the other does not. The ModuleInstance has the fields `restore` and `packageFields` in each revision.

## Goals / Non-Goals

**Goals:** after a way back every object is as it was then, or nothing has changed.

**Non-Goals:** bringing back what only the files set. The ModuleInstance has no place for it.

## Research & Decisions

### When it is checked

**Options considered**:
1. When somebody goes back. The files can be gone by then, and a field that the newer version brought would look like one of the files.
2. During the apply, by a second build.

**Decision**: 2, right before the first write, and only when a revision is added or gets other objects, or when it has no check yet. **Rationale**: an interrupt then has changed nothing, and no revision is written without its check. An apply that changes nothing costs as much as before.

### What the second build takes

Only what the revision holds: module, version, values, and the catalogs that it notes. When it notes none, the platform of the first build. So whatever a revision lacks is found now and not later.

### What counts as what

| The second build | `restore` |
| --- | --- |
| not done, because the first one read a folder in place of the registry | `LocalModule` |
| fails, because the registry does not hold something | `LocalModule` |
| fails for another reason | absent, as for a version that nobody checked |
| gives the same render digest | `Exact` |
| gives another one | `PackageFields`, with the names of up to 20 fields, the keep mark first |

### A version that nobody checked

An earlier release applied it, or the check failed. Its render digest is compared with that of the new build. **Decision**: when they differ, the command refuses. **Rationale**: a newer catalog and a field of the files look the same then.

Without a Platform in the cluster, such a version does not say which catalogs its files named, and the module often names older ones. The command first tries those that the revision next to it notes for the same module. The digest decides whether they were the right ones.

### Another catalog

For a version that is `Exact`, other objects can only come from another platform or catalog. That is how every apply works after an update of the catalog, so the command says it and goes on.

### The keep mark

**Context**: an apply takes an annotation off that it set before and no longer sets. The mark of the files is not in the record.
**Decision**: the command looks at each object that stays. When it has the mark, nobody set it by hand, and the version that comes back does not set it, then the version that runs is built from the record too. When that one sets the mark, it is the module's: the command names it and goes on, because the earlier version never had it. Else the files set it, and the command refuses. When this cannot be found out, it refuses too.

An object that the earlier version does not have keeps its mark, and with it stays in the cluster.

### Exit codes

Every refusal is 2. A registry or a cluster that does not answer is 3, and one that denies is 4.

## Interfaces

```go
// package apply
type Request struct {
	// ...
	// FromRevision builds the instance from what a revision holds alone. Nil:
	// nobody checks whether that gives the same objects.
	FromRevision func(ctx context.Context, version revisions.Revision) (*render.Result, error)
}

// package render
// FromRevision builds what version holds of the instance of files, as the CLI
// applies it.
func FromRevision(ctx context.Context, files *Result, version revisions.Revision, opts RecordOpts) (*Result, error)
```

Example:

```text
$ opm instance rollback limits 2 -n limits
revision 2 of instance "limits" cannot be brought back: its files set what the ModuleInstance does not hold
  Deployment/limits-web .spec.template.spec.containers[name="web"].resources.limits.memory
Apply that version from its files, or name another revision. Nothing was changed
```

After an apply:

```text
'opm instance rollback' cannot bring this version back: only its files set Deployment/limits-web .spec.template.spec.containers[name="web"].resources.limits.memory
```

## Risks / Trade-offs

- [The second build takes time] -> only when something changes, and modules are in the local cache then.
- [A newer catalog gives an instance with such fields a further revision] -> it costs a place in the list.
