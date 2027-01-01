# Design

## Context

The apply asks `kubernetes.TakeOverRefused`, which plans a takeover for every refusal and sends them only when each refusal has one. A dry run gets its refusals from `kubernetes.Apply`, and the diff from its own dry run of each object.

## Goals / Non-Goals

**Goals:** the dry run and the diff say what the apply does.

**Non-Goals:** checking the rest of such an object. Only a write of the ownership would show it, and neither command writes.

## Research & Decisions

### One rule for the three commands

**Options considered**:
1. The diff judges each object for itself. It then promises a takeover that the apply does not make when another object stays refused.
2. The plan stands apart from the sending, for a set of refusals, and all three use it.

**Decision**: 2. **Rationale**: a preview that follows another rule than the apply is wrong in some case.

### Finished tasks

**Decision**: the plan is made after the finished tasks are sorted out, in the dry run and in the diff as in the apply. **Rationale**: they are refused too, and have an answer of their own.

## Interfaces

```go
// PlanTakeOver says what the apply by manager would take over for the
// refusals. ok is false when one of them stays; HeldBy then names other
// programs. It writes nothing.
func PlanTakeOver(ctx context.Context, client *Client, refused *ApplyResult, manager string) (taken []TakenOver, ok bool)
```

The owner is the field manager of the runtime that applies the instance, so the plan for an instance of the controller asks for its entries.

## Risks / Trade-offs

- [The real apply is refused for a second reason] -> both commands say that the rest of the object is not checked.
- [The controller of the cluster is older] -> the line names the version from which on it holds.
