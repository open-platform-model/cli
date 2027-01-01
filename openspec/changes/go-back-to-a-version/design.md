# Design

## Context

`render.FromRecord` builds an instance from its record, and takes another version and other values than those of today. `apply.Execute` applies a build: it checks, applies, prunes and writes the record. So going back is a build from an entry and an ordinary apply of it.

## Goals / Non-Goals

**Goals:** an earlier version comes back whole, with the checks of every apply, and the record never loses or invents a version.

**Non-Goals:** data. The contents of disks stay as they are.

## Research & Decisions

### How the list is written

**Context**: the CLI writes its other status fields as one document with server-side apply. An earlier CLI sends that document without the list.
**Options considered**:
1. In that document. The next apply of an earlier CLI then removes the list.
2. A JSON merge patch. A cluster was asked: the list then stays. But a merge patch drops each `null` in the values, and a version would come back with other values.
3. A JSON patch that replaces the list as a whole and carries the `resourceVersion`.

**Decision**: 3. **Rationale**: the values stay exact, an earlier CLI leaves the list alone, and two writers cannot lose an entry of each other.

### When an entry is added

**Decision**: right after the record of an apply was written, also of one that did not finish. **Rationale**: the record then holds that version, so it is the one that runs, and going back starts from it. An apply that changed no object and wrote no record adds nothing. The list is computed from the record as it is at that moment, so a lost answer or a second try adds no second entry. When the record holds another version by then, another command wrote it, and that one adds its own entry.

### When a version counts as healthy

**Decision**: by the rule of `opm instance status`. It is looked at twice: when `--wait` ends well, and right before an apply changes the version. **Rationale**: most people apply without `--wait`, and the moment before the next change is the last one at which anybody can tell. An object that cannot be read leaves the version unmarked.

### The catalogs without a Platform

**Context**: a cluster was asked. Without a `Platform`, the CLI takes the catalogs from the files of the instance. A build from the record alone took the catalog that the module pins, and gave another Deployment.
**Decision**: such an entry notes the path and the version of each catalog, and going back uses them. With that the objects were the same.

### A list that cannot be written

**Decision**: a warning, and the apply ends as it would have. **Rationale**: the app runs, and its inventory is recorded. The next apply adds the version.

## Commands

`opm instance history <name> [--revision <n>] [-o table|wide|yaml|json]`

`opm instance rollback <name> <revision> [flags]`

| Flag | Type, default | Meaning |
| --- | --- | --- |
| `--dry-run` | bool, `false` | show what would change, and change nothing |
| `--timeout` | duration, `5m` | how long to wait until the app is healthy |
| `--platform`, `--skip-unprovided` | as in `opm instance apply` | |
| `-n`, `--namespace`, `--kubeconfig`, `--context` | as elsewhere | |

Exit codes of `rollback`: 0 the app runs in that version and is healthy; 1 a usage error, or that version was applied and is not healthy, or the apply failed; 2 refused, nothing changed; 3, 4, 5 no connection, no permission, no such instance or revision.

```text
$ opm instance history shop -n shop
REVISION  VERSION  APPLIED           HEALTHY  CHANGED
1         v1.1.0   2026-12-01 09:12  yes      -
2         v1.2.0   2026-12-14 16:40  yes      version
3         v1.2.0   2026-12-29 14:05  no       image.tag  <- runs now

$ opm instance rollback shop 2 -n shop
Going back from revision 3 to 2: v1.2.0, applied 2026-12-14, healthy.
The contents of disks do not go back.
1 object changed, none created, none deleted.
The shop is healthy. It is revision 4 now, the same as 2.
```

## Interfaces

```go
// package inventory
type Record struct {
	// ...
	Revisions []revisions.Revision
}
func ReviseRecord(ctx context.Context, client *kubernetes.Client, name, namespace string,
	change func(now *Record) []revisions.Revision) error

// package render
type RecordOpts struct {
	// ...
	Catalogs       []revisions.Catalog // used where the cluster has no Platform
	PlatformFlag   string
	SkipUnprovided bool
}

// package apply
type Restore struct {
	To, From int64  // the revisions
	Command  string // what to run again, in messages
	Done     func(Outcome)
}

// package rollback: which revision, and the way there. It prints nothing.
func Plan(rec *inventory.Record, to int64) (*Target, error)
func Execute(ctx context.Context, req Request) (*Outcome, error)
```

```text
record -> Plan -> FromRecord -> apply.Execute (checks, apply, prune, record, list) -> wait -> healthyAt
```

## Risks / Trade-offs

- [The command is killed while it goes back] -> the record says that an apply did not finish, as today, and the same command finishes it.
- [Somebody applies another version while the command builds] -> the command sees that the newest revision is another one, and changes nothing.
- [Values of earlier versions stand in the record] -> no output shows one unless it is asked for with `--revision`.
