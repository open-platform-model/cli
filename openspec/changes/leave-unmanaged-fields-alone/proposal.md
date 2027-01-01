# Proposal

## Why

Somebody who scales a Deployment by hand, or changes an image to get through the night, loses that change at the next apply: it sets every field to the value of the module. There is no way to tell OPM that one field belongs to somebody else.

An apply also reads each object right before it writes it. When that read fails, it goes on as if the object were not there. Then it could not see which fields to leave alone.

## What Changes

- An object can name fields in the annotation `opmodel.dev/unmanaged-fields`, one on each line, in the form that Kubernetes writes in a conflict, such as `.spec.replicas`. The annotation can be set by the module or by hand. `opm instance apply` and `opm module apply` leave these fields as they are in the cluster. A dry run and `opm instance diff` show the same.
- The output names each field that was left alone and that differs from the module, and warns about each line that names no field. It never prints a value.
- An object that cannot be read right before its apply is read again for some seconds. Then it is not applied, and the command fails and names it.

SemVer: MINOR. Without the annotation nothing changes, apart from the failed read: there an apply fails that went on until now.

## User stories

- As an operator, I want to scale an app by hand and keep that number at the next apply, so that OPM does not undo a decision that is mine.
- As an author of a module, I want to leave a field to another program, so that the two do not fight over it.
- As an operator who made a typing error in the annotation, I want to be told, so that I do not believe the field is safe.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `mod-apply`: what an apply sends for an object that names fields, and what it does with an object that it cannot read.
- `inst-commands`: the diff of such an object.
- `apply-pruning`: an object with a mark that was set by hand, when it cannot be read or also names fields.
- `disk-guard`: the disks of a StatefulSet that names fields.

## Impact

`internal/kubernetes`, `internal/inventory`, `internal/cmd/instance`. Commands: `opm instance apply`, `opm module apply`, `opm instance diff`. Each object is read once more, before the check that comes before the first write. The library pin needs `fieldowner.KeepUnmanaged`.
