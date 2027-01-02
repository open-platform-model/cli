# Design

## Context

The library chooses the last healthy version and limits the list. The CLI adds an entry after each apply. The record holds the version that runs, with the digest and the time of the last apply that finished.

## Goals / Non-Goals

**Goals:** one short command that always means the same, also for an instance that an earlier release applied.

**Non-Goals:** finding out beforehand that a version cannot be built again in full.

## Research & Decisions

### The version that no list has

**Context**: an earlier release writes the record and no list. So after an update the list is missing, and when both releases are in use the newest entry is not the version that runs.
**Options considered**:
1. Add the running version when the next apply writes its own.
2. Ask the user for it.

**Decision**: 1. **Rationale**: the record still holds everything that an entry needs, until the apply writes over it. The apply looks at the health of that version as it does for an entry. An apply that did not finish leaves a record that says nothing certain about what ran, so nothing is added from it. The same holds for a value that somebody wrote into the record by hand: the digests of the module and of the values that the last apply wrote, which every release writes, are not those of that value then.

Until that apply, `history` and `rollback` count the running version as the next entry of a list that there is. So the numbers that they show are those that the record will have.

### The same command again after an interrupt

**Decision**: when the newest version is a way back that was never seen healthy, the command without a number applies that one again and waits. **Rationale**: else the second try would pass it over, because it runs now, and go one version further back. The record cannot tell an interrupt during the wait from a version that does not work, and an app with a database is at more risk with each step. Whoever wants to go further names a revision.

### No healthy version

**Decision**: the command changes nothing, exits 2 and names each version with the reason why it is not taken. It does not guess. **Rationale**: a program can work for months and be down at the moment when somebody looks, and only the user knows.

### A limit of zero

**Decision**: the next apply empties the list, also one that changes nothing else. `history` and `rollback` say that remembering is turned off.

## Commands

`opm instance rollback <name> [revision] [flags]`

```text
$ opm instance rollback shop -n shop
Going back from revision 4 to 2: v1.2.0, applied 2026-12-14, healthy.
Skipped 3: it was never seen healthy.
The contents of disks do not go back.
1 object changed, none created, none deleted.
shop is healthy. It is revision 5 now, the same as 2.
```

## Interfaces

```go
// package inventory
type Record struct {
	// ...
	RevisionLimit int // spec.revisionHistoryLimit, or 10
}

// Versions is the list with the version that runs as its last entry.
func (r *Record) Versions() []revisions.Revision

// package rollback
type Target struct {
	From, To revisions.Revision
	Skipped  []revisions.Revision // newest first
}

// Plan chooses the last healthy version when to is 0.
func Plan(rec *inventory.Record, to int64) (*Target, error)
```

## Risks / Trade-offs

- [The entry from an earlier release notes no catalogs] -> in a cluster without a `Platform`, its build can take another catalog than it had.
