# Design

## Context

`kubernetes.Preflight` sends each object as a server-side dry run and returns the refusals. `internal/workflow/apply` then sorts finished tasks out of them and stops when one is left. The steps that move ownership today (`beforeApply`) run in the turn of each object, after the preflight, so they come too late for this refusal.

## Goals / Non-Goals

**Goals:** the refusal of a list entry in the way no longer stops the apply; no half applied instance.

**Non-Goals:** taking back changes by hand that Kubernetes does not refuse.

## Research & Decisions

### Who decides what is taken

**Context**: the ownership rules hold for the CLI and the controller alike.
**Options considered**:
1. Take over everything that `kubectl` wrote, as Flux can. It removes changes by hand that are not in the way.
2. Ask `fieldowner.TakeOverRefused` of the library, which returns a patch for the entry in the way.

**Decision**: 2. **Rationale**: the CLI holds no copy of what the library decides, and only the entry in the way goes. `From` is `fieldowner.Kubectl`, `Managers` are both OPM programs, `Owner` is the field manager of the CLI.

### Where the takeover stands

**Options considered**:
1. Inside `kubernetes.Preflight`. A finished task, which is refused too and has an answer of its own, would block every takeover.
2. In the workflow, after the finished tasks are sorted out and before the first write.
3. In the turn of each object. A second refusal would leave the instance half applied.

**Decision**: 2, and 3 only for an object that the preflight could not check.

### One takeover for each object

**Decision**: a refusal after the takeover is final. **Rationale**: it has another cause, and the user has to see it. No value of the object changed, so it runs on.

The one exception is a new change with `kubectl` between the check and the apply of the object: the apply takes it back once more in the turn of the object, names both, and does not try a third time.

## Interfaces

```go
// TakenOver is what a takeover took on one object.
type TakenOver struct {
	Kind, Name string
	Fields     []fieldowner.TakenField
}

// TakeOverRefused takes over what stands in the way of the refused objects
// when that answers every refusal, removes the answered ones from
// refused.Errors and returns what it took.
func TakeOverRefused(ctx context.Context, client *Client, refused *ApplyResult) []TakenOver
```

A refusal that stays carries the programs that hold the entry (`resourceError.HeldBy`).

```text
Preflight -> tasks sorted out -> TakeOverRefused -> refusals left? stop : apply
```

## Risks / Trade-offs

- [The takeover is written and the object is then refused] -> no value changed, and the output says it.
- [A later Kubernetes words the refusal in another way] -> the library returns nothing, and the refusal is reported as before.
