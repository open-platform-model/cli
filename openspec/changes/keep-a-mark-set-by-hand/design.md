## Context

A server-side apply with force takes every field that it sends. The library answers whether that would take off a mark that a person set: `fieldowner.KeepSetByHand` is true when the render says `false`, the live object is marked, and the managed fields name a writer other than the OPM runtimes.

## Decisions

### The annotation is left out of what is sent

The object is read before each apply already. When the library answers yes, a copy of the rendered object without the annotation is applied. The rendered object itself is not changed, because the caller records and prints it.

Considered: apply `true` in the name of the CLI. Then the mark would count as one of the module, and the next version could take it off.

### One place for the apply and the diff

The same function in `internal/kubernetes` cuts the object for the apply, its dry run, the diff, and the comparison without a dry run. So none of them can promise what the others do not do.

### A finished task that is replaced

A finished `Job` that a new version changes is deleted and created again, and gets the annotations of the module. This is as before for every annotation that was set by hand.

## Error handling

No request is added, so there is no new error. A mark set between the read and the apply can be missed, as with every other check of an apply.
