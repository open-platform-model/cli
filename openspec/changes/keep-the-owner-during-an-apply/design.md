# Design

## Context

`writeRecord` and the edit of an instance of the controller both call `inventory.ApplySpec`, a server-side apply with force. It carries `spec.owner` from the start of the command and no `resourceVersion`, so it writes over whatever is there.

## Goals / Non-Goals

**Goals:** after a move, the owner is who the move named, whatever else ran at the same time.

**Non-Goals:** a lock. An apply that began before the move may still change objects after it. Two appliers for a short time do no harm that the next apply does not repair, and a lock that a killed command leaves behind would stop everybody.

## Research & Decisions

### How the owner is kept

**Options considered**:
1. Leave `spec.owner` out of the document. Server-side apply then gives the field up, and the API server removes it.
2. Read the record, and apply with its `resourceVersion`. The API server refuses the write when something changed in between, and the command reads again.

**Decision**: 2, in one function of `internal/inventory` that both writers use. **Rationale**: it has no gap between the look and the write. A change that leaves the owner only costs another round, and the record write already tries again in this way for the status.

### What becomes of the objects that were applied

**Options considered**:
1. Write the inventory into the status anyway. The controller writes the same field, and nothing would make it look at it soon.
2. Write nothing, and name what no record lists.

**Decision**: 2. **Rationale**: the record belongs to the controller then. Another `opm instance apply` writes the version into the ModuleInstance, and the controller applies and records all of it, also the objects named.

### When the command looks

Before the first change, because the checks take seconds and a refusal is free there. The first change can be the takeover of fields that kubectl holds, which is a part of the checks. An apply that creates the namespace of the instance does not look: the instance cannot be there. Before the prune, because the controller may need what the CLI would delete. With each write of the record. Not before each object: it would double the requests and still leave a gap.

## Interfaces

```go
// package inventory
// ErrOwnerChanged is wrapped by the error of a write that stopped because the
// instance has another owner than the writer took it for. Nothing was written
// then. The error is an *OwnerChangedError, which has the instance as it is now.
var ErrOwnerChanged = errors.New("the instance has another owner now")

// CheckOwner reads the instance, and is an *OwnerChangedError when owner does
// not have it.
func CheckOwner(ctx context.Context, client *kubernetes.Client, name, namespace, owner string) error

// ApplySpec and ApplySpecRecord keep their signatures. They read the record
// first and write only while its owner is the one of in.
```

Example:

```text
$ opm instance apply
ERROR the controller looks after shop now: it was moved while this apply ran, so what it applied is not recorded
      Applied: 3 objects, pruned: 0
      This apply created what no record lists: ConfigMap/shop-extra
      Run 'opm instance apply' again: it gives this version to the controller
```

## Risks / Trade-offs

- [The app runs a mix until the next apply] -> said in the error, and the exit code is 1.
- [Somebody creates the instance between the last look of a first install and its write] -> that record is written over, as today. Server-side apply has no "only when it does not exist", and a move needs an instance that is there.
- [The owner cannot be read] -> before the first change the apply ends and changes nothing. Before the prune it deletes nothing, tries to record what it applied and ends with an error. At the record write it is a failed record write.
- [One more read for each write of a record] -> it is one small object.
