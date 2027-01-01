## Context

A server-side apply with force takes every field that it sends. The library answers whether that would take off a mark that a person set: `fieldowner.KeepSetByHand` is true when the render sets another value than the live object has, the live object is marked, and the managed fields name a writer other than the OPM runtimes.

## Decisions

### The annotation is left out of what is sent

The object is read before each apply already. When the library answers yes, a copy of the rendered object without the annotation is applied. The rendered object itself is not changed, because the caller records and prints it.

Considered: apply `true` in the name of the CLI. Then the mark would count as one of the module, and the next version could take it off.

### One place for the apply and the diff

The same function in `internal/kubernetes` cuts the object for the apply, its dry run, the diff, and the comparison without a dry run, and the check before the first write. So none of them can promise what the others do not do.

### The diff for a controller that is older than the mark

Such a controller writes the value of the module over the mark. The diff then compares with the annotation, so that it shows the loss. The version is read only when the render sets the annotation.

### A finished task that is replaced

A finished `Job` that a new version changes is deleted and created again, and gets the annotations of the module. This is as before for every annotation that was set by hand.

## Error handling

The check before the first write reads an object when its module sets the annotation. When that read, or the one of the apply, fails with anything but "not found", nobody knows whether the object is marked, and a `false` is left out. A value that holds the object is sent, because the mark may be that of the module, and leaving it out would take it off. So a wrong value of the module can still take over a mark set by hand when that read fails. To stop instead would leave the instance half applied for one lost answer. A user who may not read the objects does not get this far: the ownership check refuses the apply. When the apply has to read an object again, because somebody changed it while the apply took over the fields of the controller, it looks at the mark again too. A mark set after the last read and before the apply can be missed, as with every other check of an apply.
