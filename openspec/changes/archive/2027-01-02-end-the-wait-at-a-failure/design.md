# Design

## Context

Both waits exist: `kubernetes.Wait` polls the objects of an instance of the CLI, and `inventory.WaitForHealthy` the report of the controller. The library answers with `health.Failed` whether Kubernetes calls an object failed for good.

## Decisions

### Only what Kubernetes calls failed ends the wait

**Decision**: `health.Failed` decides for an object, and the two reasons that the library names for a report of the controller.
**Rationale**: a wrong "failed" is worse than a slow one. An app that crashes twice until its database is up is not broken.
**Else**: signs such as a crashing pod or an image that cannot be pulled.

### An old report of a stuck rollout is waited out

**Decision**: a stuck rollout ends the wait only when it is news: an earlier look found the Deployment without the report.
**Rationale**: an operator repairs the cause, such as a missing Secret or a full quota, and applies again. In a cluster, the report then stood for 2 to 36 more seconds, until the app was available. A wait that ends there calls a repaired app broken. The price is that a rollout that stays stuck is waited for until the time is over.
**Else**: comparing the report with the time of the apply. Kubernetes renews the time of a report, and clocks differ.

For an instance of the CLI, one look is enough, because the object shows whose generation the report is about. After a change of only the replicas, Kubernetes shows the old report first for the earlier and then for the new generation, before it takes it back. So the report counts as present whatever generation it is about.

For an instance of the controller, only `Healthy` is there. The controller can judge before Kubernetes observed the change and report `NotRolledOut`, and report the old failure at its next look, some 10 seconds later. So the absence has to last 20 seconds. A rollout that moves on for less than that before it is stuck again is waited for until the time is over; the default deadline is 10 minutes.

### All objects are judged at one look

**Decision**: each look of the health wait reads every object, except a Job that it saw complete, and then the `ModuleInstance`. The wait ends well when all are healthy and the record still holds the digest of this render.
**Rationale**: an object that was healthy can crash while a slower one starts. And after an apply of somebody else, the objects are those of another version.
**Else**: reading the healthy ones once more at the end. That is less to read, and it sees a failure later. The client has no limit on its requests, so the reads cost little.

The record is read after the objects. A look between the last write of another apply and its record can still take the objects of that apply for its own. That gap lasts as long as the other apply waits for a new definition or a replaced task. A rollout that is still going is not healthy within it. An object that is healthy at once is, and only a mark on the objects themselves could tell it apart.

### The failure check belongs to the health wait alone

**Decision**: the poll loop gets an optional check, and only the wait behind `--wait` sets it:

```go
// WaitHealthy is Wait for HealthyPredicate that ends with a *FailedError as
// soon as Kubernetes reports an object as failed.
func WaitHealthy(ctx context.Context, client *Client, objs []*unstructured.Unstructured, since time.Time) error

// FailedError names the objects that have failed, with their reasons.
type FailedError struct{ Failed []FailedObject }

type FailedObject struct {
	Object *unstructured.Unstructured
	Reason string // one of the reasons of the library's health package
}
```

`inventory` gets one more end, `WaitFailed`.
**Rationale**: a delete waits for failed Jobs too, and there a failure is no reason to stop.

One look reads all objects before it ends, so that the error names all that failed.

### An unchanged task is waited for

**Decision**: the wait gets the applied resources and the tasks that the preflight left as they are, because the API server refuses to update them.
**Rationale**: they are objects of the version that was applied.
**Else**: naming the gap in the help. Then `--wait` would still say "healthy" beside a failed task.

## Output

```text
Error: instance "shop" was applied but is not healthy: Job/shop-migrate in shop has failed (JobFailed)
The resources are in place. Inspect them with:
  opm instance status shop -n shop
```

For an instance of the controller: `instance "shop" was applied but is not healthy: JobFailed: 1/2 objects ready: Job shop/shop-migrate (NotReady)`.

Exit code 1, as for a wait that ran out of time.

## Risks

- A rollout that gets stuck, recovers and gets stuck again between two looks is one report for the wait, which then goes on until its time is over.
- A controller that does not know `JobFailed` reports `NotRolledOut`, so there a failed Job ends the wait only when the time is over.
