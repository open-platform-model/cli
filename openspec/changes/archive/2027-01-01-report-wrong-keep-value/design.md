## Context

`ownership.InvalidKeep` of the library returns a value that is not allowed. `ownership.MarkedKeep` treats it as a mark, and it alone decides what stays.

## Decisions

### The value is read from the answer of the API server

An apply sends the rendered object, and somebody can have set the annotation by hand. The answer of the API server holds the stored object, so `ApplyResult.WrongMarks` is filled from it, with no request more. A dry run gets the same answer without a write.

Considered: look at the rendered objects only. It misses every value that was set with `kubectl`.

### A stale object is read once more

The prune does not return the object it judged. Only an object that its mark kept is read again for its value, so an apply without marks sends no request more.

### The diff uses the object that an apply would store

Where the dry run of the diff gives an object, its value counts. Else the value of the render counts, and without one the value of the live object.

### The text says what happens to the object

The CLI and a controller that knows the mark keep the object until the value is corrected. An older controller deletes it. When the version cannot be read, the text names the version from which a controller keeps it.

## Error handling

A wrong value is a warning and never an error. A failed read of a kept object adds no warning.

## Example

```text
WARN Cluster/club/guestbook-db: the annotation opmodel.dev/keep has the value "ture"; allowed are "true" and "false". The object is kept until it is corrected
```
