# Design

## Context

`inventory.ApplySpec` is the one writer of the spec today, a server-side apply of the whole document of the CLI. `inventory.WaitForReconcile` and `inventory.AwaitHandover` are the two waits for the controller: for a written spec to be applied, and for the controller to let go of an instance.

## Goals / Non-Goals

**Goals:** a healthy instance moves there and back, no pod restarts, and nothing of the controller stays on the record.

**Non-Goals:** finding out before the move whether it can work, and repairing a move that failed.

## Research & Decisions

### How the three fields are written

**Context**: tried against a real API server.
**Options considered**:
1. Server-side apply with the document of the CLI. The next `opm instance apply` leaves the account and `prune` out of its document, so the API server removes them.
2. A merge patch that carries the `resourceVersion`.

**Decision**: 2. **Rationale**: the fields survive the next apply, and nobody sees a half done move. The field manager is `opm-cli`.

### A conflict

**Context**: the controller writes the status of an instance, which changes the `resourceVersion` and nothing that matters here.
**Decision**: after a conflict the record is read again. When spec generation, deletion state and inventory are as before, the patch is sent once more, a few times at most. Else the move stops.

### When `spec.prune` is turned on

**Decision**: only when it is absent. **Rationale**: without it the controller leaves the objects running when the instance is deleted, while the CLI removes them. Only the owner should change, not what a delete does. A `false` is a choice of somebody.

### What ends the wait

**Options considered**:
1. `WaitForReconcile`. It ends at the first `Ready=False`, also where the controller tries again a moment later, such as while an account has just been created.
2. A wait of its own that ends at `Stalled` and `Suspended`, after which the controller does nothing by itself.

**Decision**: 2. Both use `Record.ReadyFor`, so a report on an earlier generation never counts. `Healthy` is not awaited: an instance that was unhealthy before has to be able to move.

### Why the CLI removes the finalizer

**Context**: the controller lets go of an instance of the CLI and leaves its finalizer, so that it can clean up if it gets the instance back.
**Decision**: the command removes it after the acknowledgement. **Rationale**: with it, a delete hangs once the controller is gone.

### The wait for the controller to let go

**Decision**: the wait of `opm instance delete` is used, and only its words are split off: it says "nothing was deleted" and "going on with the recorded list of objects", which mean nothing here.

## Command

`opm instance handoff <name> --to controller|cli [flags]`

| Flag | Type, default | Meaning |
| --- | --- | --- |
| `--to` | `controller` or `cli`, required | who looks after the instance afterwards |
| `--service-account` | string, empty | the ServiceAccount that the controller uses for this instance; only with `--to controller` |
| `--timeout` | duration, `5m` | how long to wait for the controller |
| `-n`, `--namespace`, `--kubeconfig`, `--context` | as elsewhere | |

Exit codes: 0 the instance is where it should be; 1 a usage error, or the move did not end well; 2 refused, nothing changed; 3, 4, 5 no connection, no permission, no such instance.

```text
$ opm instance handoff shop -n shop --to controller --service-account shop-applier
waiting for the controller to apply shop (timeout 5m0s)
The controller looks after shop now.
2 objects, none created, none deleted, none restarted.
A delete of the instance removes its objects.
Back: opm instance handoff shop -n shop --to cli

$ opm instance handoff shop -n shop --to cli
The CLI looks after shop again. No object was changed.
```

## Interfaces

```go
// package handoff: the move and the wait. It prints nothing.
func ToController(ctx context.Context, req Request) (*Outcome, error)
func ToCLI(ctx context.Context, req Request) (*Outcome, error)

// package inventory
// Handover is what a move writes. An empty ServiceAccount and a false
// TurnPruneOn leave the field as it is.
type Handover struct {
	Owner          string
	ServiceAccount string
	TurnPruneOn    bool
}
func PatchHandover(ctx context.Context, client *kubernetes.Client, rec *Record, to Handover) (*Record, error)
func ReleaseFinalizer(ctx context.Context, client *kubernetes.Client, rec *Record) error
func AwaitLetGo(ctx context.Context, client *kubernetes.Client, rec *Record, timeout time.Duration, waiting func()) (last *Record, warning string, err error)
```

```text
record -> gates -> objects before -> PatchHandover -> wait -> objects after -> report
record -> gates -> PatchHandover -> AwaitLetGo -> ReleaseFinalizer -> report
```

## Risks / Trade-offs

- [The command is killed after the write] -> the controller has the instance, and the same command only waits and reports.
- [The controller runs and never acknowledges] -> the finalizer stays, because an apply of it may still add objects.
