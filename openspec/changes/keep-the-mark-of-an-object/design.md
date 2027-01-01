# Design

## Context

`apply.ControllerBuild` builds an instance of the controller without its files and names what only the files set. A mark `opmodel.dev/keep` is one of these fields so far. Since the controller 1.7.0 the mark has an effect.

## Goals / Non-Goals

**Goals:** nobody believes that an object is protected when it is not; a move never loses a mark that somebody set by hand.

**Non-Goals:** bringing the mark of the files to the controller. That needs a place in the `ModuleInstance`.

## Research & Decisions

### Which object counts as marked already

**Options considered**:
1. Every object that carries the annotation in the cluster.
2. Only one whose annotation somebody else than the OPM programs holds, by the managed fields.

**Decision**: 2. **Rationale**: a mark that came with an earlier version of the module goes when the new version no longer has it, and then only the files have it. The library judges it in `KeepSetByHand`. When the managed fields do not say who holds the annotation, it counts as set by hand.

### An object that cannot be marked by hand yet

The object can come with this very version, or its mark is held only by the controller, and then `kubectl annotate` with the same value changes nothing. The output then says to take the mark out of the files, apply, and mark the object afterwards.

### What is not known

When the object cannot be read, or when the build without the files fails and the object carries no mark, the command refuses too, with the exit code of that failure. To go on with a warning would be the false safety that this change removes. A failed build alone, without such a mark, only warns as before.

### A controller that does not know the mark

It is older than 1.7.0 and would delete the object in any case. The refusal says so, because the mark on the object does not help there. The move then also shows a value of the module that this controller would write over a mark set by hand.

### A marked object that the module no longer has

The controller keeps it and takes it off its list, and writes nothing to it, so its label names the CLI for ever. The wait of the move therefore looks only at objects that the controller lists after its apply. The same holds for a claim or a definition that stays.

## Interfaces

```go
// package kubernetes

// MarkedByHand reports that the keep annotation holds live, and that an apply
// without it leaves it there, because somebody set it by hand.
func MarkedByHand(live *unstructured.Unstructured) bool

// CompareApply gets takesOffMarks: whether the one that will apply does not
// know the keep annotation and writes over one that was set by hand.
func CompareApply(ctx context.Context, client *Client, rendered []*unstructured.Unstructured, takesOffMarks bool) []Comparison

// package apply

// Dropped is what the controller will not apply of the files.
type Dropped struct {
	// Text names it, empty when there is nothing.
	Text string
	// Marked are the objects that only the files mark to be kept; all marked
	// ones when the build failed with Unknown.
	Marked  []*unstructured.Unstructured
	Unknown error
}

// Warning is the text for a failed build, with what follows from it.
func (d Dropped) Warning(consequence string) string
```

`ControllerBuild` gives a `Dropped` in place of the text. `opm instance diff` uses the text alone.

Example:

```text
$ opm instance apply
Error: nothing was applied. The controller would not see this mark of the files, and a delete could remove the object:
  PersistentVolumeClaim/shop-data  .metadata.annotations.opmodel.dev/keep
Put it into the module, or onto the object:
  kubectl annotate persistentvolumeclaims shop-data -n shop opmodel.dev/keep=true
```

## Risks / Trade-offs

- [An instance with such a mark in its files no longer takes an apply] -> the mark is new, so few have it, and two commands solve it.
