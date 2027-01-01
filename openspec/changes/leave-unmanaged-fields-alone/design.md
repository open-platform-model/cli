# Design

## Context

The library answers what to apply: `fieldowner.KeepUnmanaged` takes the live object and the render and returns the object to send, the fields that differ, and the lines that it cannot follow. It is to be called before the other functions of that package, which then get its result as the render.

## Decisions

### One function for every place

**Decision**: one function in `internal/kubernetes` calls the library. The check before the first write, the apply, the takeover, the diff and the disk guard use it:

```go
// LeftAlone is what an apply leaves alone on one object, because the object
// names it in opmodel.dev/unmanaged-fields.
type LeftAlone struct {
	Kind, Namespace, Name string
	// Fields differ from the module and keep the value of the cluster.
	Fields []string
	// Ignored are the lines that name no field that can be left alone.
	Ignored []string
}

// Lines and Warnings word it for the user.
func (l LeftAlone) Lines() []string
func (l LeftAlone) Warnings() []string

// leaveUnmanaged is what the apply of rendered over live sends, live may be nil.
func leaveUnmanaged(rendered, live *unstructured.Unstructured) (*unstructured.Unstructured, LeftAlone)
```

**Rationale**: no place can promise something else than the apply does.

`DiffResult` gets `LeftAlone []LeftAlone`, one entry for each object with a field or a line to name, and `DiffOptions` gets `IgnoresUnmanaged`, for a controller that does not know the annotation. `inventory.ControllerLeavesFieldsAlone(ctx, client) bool` reads it from the `Platform`.

### The apply holds only for the object that was read

**Decision**: when the library returned another object than the render, the apply carries the `resourceVersion` of the live object that it was made from. After a conflict the object is read and judged again, a few times at most, as the other steps before an apply do. The dry run carries none.
**Rationale**: without it, a change made between the read and the apply is put back although the field is named.
**Else**: for an object without the annotation nothing changes, so it is sent without a version.

### An object without an answer is not applied

**Decision**: a read without an answer (`Unanswered`) is tried again after a quarter, a half, one and two seconds. All objects of one apply share ten seconds of such waiting. A refused read is not tried again.
**Rationale**: the annotation could stand on the object, so a blind apply could overwrite what it protects. The same read feeds the guard for the size of a claim and the removal of old keys of a Secret, which a blind apply leaves out too.
**Else**: stopping the whole apply at the first failed read leaves it half done because of one answer of 500.

The check before the first write reads once and stops without an answer: nothing was written, so the command can be run again.

## Output

```text
INFO shop: Deployment/web: leaves .spec.replicas alone (opmodel.dev/unmanaged-fields)
WARN shop: Deployment/web: opmodel.dev/unmanaged-fields holds ".spec.replica", which names no field that OPM can leave alone
INFO shop: r:Deployment/shop/web    = unchanged
```

An object that was not read: `Deployment/web: could not be read, so it was not applied: <error>`.

## Risks

- One more read for each object in the check before the first write.
- An object that names fields and changes all the time is tried a few times and then not applied.
