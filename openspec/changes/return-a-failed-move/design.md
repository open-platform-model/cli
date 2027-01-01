# Design

## Context

`handoff.ToController` writes owner, account and `spec.prune` in one patch and waits for the controller. A failure leaves the instance with the controller.

## Goals / Non-Goals

**Goals:** after a failed move the record says what it said before, whatever made it fail.

**Non-Goals:** finding out before the move that it will fail. Taking back what the controller did to objects before it failed: the next apply of the CLI does that, and the output says that there is something.

## Research & Decisions

### Who takes it back

**Options considered**:
1. The controller. It would have to know the values from before, and it is what does not work.
2. The command that began the move. It read them, and still runs.

**Decision**: 2. **Rationale**: nothing has to be stored in the cluster. When the command itself is killed, the values are gone: a second run only waits and reports, and `--to cli` takes the instance back.

### How it is written

**Decision**: one merge patch with the three fields, where a field that was absent is `null`, which removes it. It carries the `resourceVersion` of a fresh read, and is sent only while the three fields are the ones that this run wrote. **Rationale**: a change of the values in the meantime is somebody's work and stays, while another owner is somebody's decision.

### Ctrl-C

**Decision**: the first interrupt ends the wait, and the way back runs to its end without regard to it. A second one kills the process. **Rationale**: an app must not hang between the two owners because somebody lost patience.

### How long the way back may take

**Decision**: one minute for the controller to let go, whatever `--timeout` says. **Rationale**: `--timeout` is used up already when it was the reason. A controller that works answers within seconds.

### When `Ready=True` is no proof

**Context**: tried with an account that has the role `view`. The render is the same as before the move, so the controller has nothing to apply, reports success, and only `Drifted` says that it may not change an object. The next version fails.
**Options considered**:
1. Ask the API server for the rights of the account. Not everybody may ask.
2. Read what the controller left: the condition, and the label that it changes on each object it takes over.

**Decision**: 2. The label counts only for an object that named the CLI before. Controllers update it since 1.0.2; with an older one the move ends at the time limit and is taken back, and the message names the objects.

### A controller that does not start

**Decision**: on the way back, a Deployment without a ready replica is waited for 15 seconds, as one that the caller may not see. `opm instance delete` keeps its longer wait, since it deletes by the list of objects that the controller writes.

## Interfaces

```go
// package inventory
// RestoreHandover gives the three fields that moved shows the values of before,
// for as long as the instance still has those of moved.
func RestoreHandover(ctx context.Context, client *kubernetes.Client, moved, before *Record) (*Record, error)
```

`handoff.ToController` returns its error together with an `Outcome` when the objects changed during the failed move.

```text
write -> wait -> done? report
              -> failed, interrupted, time is up
                   -> still ours? RestoreHandover -> AwaitLetGo -> ReleaseFinalizer -> reason, exit 1
                   -> somebody else's: reason, exit 1
```

Example:

```text
$ opm instance handoff shop -n shop --to controller --service-account nobody
waiting for the controller to apply shop (timeout 5m0s)
the move did not end well, taking shop back
waiting for the controller to let go of shop
the controller could not apply shop: ImpersonationFailed: serviceAccount shop/nobody not found
The CLI looks after shop again, with the owner, the ServiceAccount and spec.prune from before
```

## Risks / Trade-offs

- [The connection is lost for longer than the tries] -> the message says that the controller can still have the instance, and how to take it back.
- [The controller is at work when the instance is taken back] -> its finalizer goes only after it has let go.
