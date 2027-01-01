# Design

## Context

The controller knows both annotations since 1.8.0. It looks at the owner before it looks at the suspension, so it lets go of an instance of the CLI in a suspended namespace. A no wins wherever it is set: `spec.prune: false`, then an annotation that says no or has a value that is not allowed, then `spec.prune: true`, then an annotation that says yes, then the default of the controller.

`inventory.ReadNamespaceMarks` and `Record.JudgePrune` give these answers to the other commands.

## Goals / Non-Goals

**Goals:** no move into a suspended namespace; a move never overrules what the namespace says; what the command says about a delete is what will happen.

**Non-Goals:** taking an annotation off. It holds for every app of the namespace.

## Research & Decisions

### A controller that is older than the annotation

**Options considered**:
1. Ask for the version, and let the move go on with a controller that ignores the annotation.
2. Refuse in any case.

**Decision**: 2. **Rationale**: the person suspended the namespace. An upgrade of the controller would suspend the moved app at once.

### An annotation that cannot be read

Who may not read the namespace gets a warning, and the move goes on with `spec.prune: true` as before. That is safe: an annotation that says no wins over it, and the controller answers a move into a suspended namespace with `Suspended`, which takes the instance back. Any other failure of the read is a check without an answer, and nothing is written.

### What the checks take for the answer

`Record.JudgePrune` answers for the instance as it is now, and the checks need the answer for the time after the move, which writes `spec.prune`. So the checks decide it from `spec.prune`, the annotation and the version of the controller, in the order of the controller. A controller before 1.8.0, or one that does not say its version, follows `spec.prune` alone.

### A namespace that is suspended during the move

The controller answers `Suspended`, and the move is taken back at once, as for `spec.suspend`. Nothing is new there.

### What a delete will do

The command reads the annotations again at its end, because the move took time, and asks `Record.JudgePrune`. The controller writes its answer in a request of its own, so the command reads the instance again for 3 seconds at most. When the controller has not reported `status.prune` for this state then, the text says that a delete may remove the objects.

## Interfaces

```go
// package inventory

// GetNamespaceMarks reads the annotations of the namespace and returns the
// failure of that read. ReadNamespaceMarks is the same for a caller that goes
// on without them.
func GetNamespaceMarks(ctx context.Context, client *kubernetes.Client, namespace string) (NamespaceMarks, error)

// KnowsNamespaceMarks reports whether the controller follows the annotations of
// a namespace. A version that is not known says no.
func (s KeepSupport) KnowsNamespaceMarks() bool
```

Example:

```text
$ opm instance handoff shop -n shop --to controller
[x] the controller runs
[ ] the namespace is suspended
      the namespace shop has the annotation opmodel.dev/suspend: "true", which suspends its apps
      The controller applies nothing there until the annotation is gone. That starts every app of the controller there again:
        kubectl annotate namespace shop opmodel.dev/suspend-
```

```text
The controller looks after shop now.
4 objects, none created, none deleted, none restarted.
A delete of the instance leaves its objects running, because the annotation opmodel.dev/prune on the namespace shop is "false".
```

## Risks / Trade-offs

- [One more request for each move] -> it is a read of one object.
