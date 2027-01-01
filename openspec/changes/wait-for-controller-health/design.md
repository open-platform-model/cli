# Design

## Context

The controller writes `Healthy` beside `Ready` since 1.0.0. It judges health right after each apply and then again after half the time since the apply, at least 5 seconds and at most 2 minutes. A healthy app is looked at again every 10 minutes, a stuck Deployment every 30 minutes. `Ready` and `Healthy` of one reconcile are written in one patch.

## Decisions

### The wait reads the report of the controller

**Decision**: the CLI reads `Healthy` and judges nothing.
**Rationale**: the user of the CLI may have no right to read the objects, and two judgements could differ.
**Else**: reading the objects of the inventory, as for an instance of the CLI.

### One function in `internal/inventory`

```go
// WaitForHealthy returns nil when the controller reports the instance healthy
// for w.Generation, ctx's error when ctx is canceled, and else *UnhealthyError.
func WaitForHealthy(ctx context.Context, client *kubernetes.Client, w HealthyWait) error

type HealthyWait struct {
	Name, Namespace string
	Generation      int64            // of the spec that was written
	Unchanged       bool             // the write changed nothing: ask for a new look first
	Timeout         time.Duration    // covers the reconcile and the health; zero is the default of 5m
	Say             func(msg string) // gets each step of the wait once; may be nil
}

// UnhealthyError says why a wait did not end well.
type UnhealthyError struct {
	End     WaitEnd // WaitTimedOut, WaitNotReconciled, WaitChanged, WaitGone, WaitRequestRefused
	Message string
	Err     error // the failed read or request behind it, when there is one
	NeverRead bool // no read of the instance worked; Err is the last failure
}
```

Any command that hands a spec to the controller can call it. Each look reads in this order: gone or being deleted, a newer generation, the request not answered, `Ready`, `Healthy`.

### A request for an unchanged instance

**Decision**: a merge patch sets `opmodel.dev/reconcile-requested-at`, and a change of `status.lastHandledReconcileAt` is the answer. Any change counts, not only the value that was sent: when two commands ask at once, the controller answers the later one only.
**Rationale**: the controller then renders and judges anew, and writes the answer with both conditions in one patch.
**Else**: taking the report as it stands, which can be 30 minutes old.
**Consequence**: the request also makes the controller begin anew with an edit that it gave up undoing. A controller before 1.1.0 does not record the answer, so the wait ends in an error there.
The annotation is not part of the applied spec document, because the next apply without `--wait` would then remove it.

### A last look before the end

**Decision**: one request when 30 seconds are left, or a quarter of the time when that is less.
**Else**: a request every few seconds, which makes the controller render each time.

## Output

```text
$ opm instance apply shop -n shop --wait
waiting for the controller to reconcile        generation=7
waiting until the instance is healthy (timeout 5m0s)
Error: instance "shop" was applied but is not healthy: timed out after 5m0s
  1/3 objects ready: Deployment shop/shop (NotReady)
The change is written and the controller goes on with it. Look at it with:
  opm instance status shop -n shop
```

For an unchanged instance, in place of the first line: `nothing changed: asked the controller to look at the instance again`.

Exit codes: 0 healthy, 1 not healthy. When the instance could not be read even once, the code of that failure (3 or 4), as before.

## Risks

- A wait with a short `--timeout` can end before the controller looks. The message then holds the last report.
