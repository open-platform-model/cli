# Design

## Context

`opm instance apply` of an instance of the controller writes `spec.module` and `spec.values` and waits. It has built the files of the instance before, and that build can hold more than module and values give. `render.FromRecord` builds an instance from its record alone; the move of an instance uses it.

## Goals / Non-Goals

**Goals:** name each such field before the spec is written; a diff that shows only what will happen.

**Non-Goals:** bringing these fields to the controller. That needs a place in the `ModuleInstance`. Refusing the apply: instances that work today would stop.

## Research & Decisions

### What is compared

**Options considered**:
1. The build of the files with the running objects. It mixes the fields of the files with what a new version of the module or a new value brings.
2. The build of the files with a build of the same module version and the same values without the files.

**Decision**: 2. **Rationale**: whatever differs comes from the files and from nothing else, and no read of the cluster is needed. The second build takes the very platform that the first one found, without reading it again, so a difference of the catalogs is none, and no message about the platform comes twice.

### How two builds of an object are compared

**Options considered**:
1. Our own rules for which field tells the entries of a list apart.
2. The typed comparison that server-side apply itself uses, with the schema in `client-go`. A kind that it does not know, or an object that does not fit it, is compared without a schema, and a list is then one value, as server-side apply treats it.

**Decision**: 2. **Rationale**: the paths are the ones that `kubectl` prints, and no list key has to be known here.

Two quantities that mean the same are equal. A list entry that is missing as a whole is named once.

### Fields that only the second build has

Files can also switch something off that the module gives. That field is not "only in the files", so it is not named. The diff shows it all the same, because it compares the cluster with the second build.

### When the second build fails

The apply goes on, with a warning that says so. The same values mostly make the build of the controller fail too, and the wait of the command then shows why. The diff takes the build of the files then, as it did before, and says so.

A module from a local folder is not built a second time: an apply refuses it, and a diff compares the files as before.

## Interfaces

```go
// package render

// WithoutFiles builds what the controller builds for the instance of files:
// its module and its values, without what else the files set. It takes the
// platform of files. Of opts it reads K8sConfig, Config and RuntimeName, which
// is that of the controller when it is empty.
func WithoutFiles(ctx context.Context, files *Result, opts RecordOpts) (*Result, error)

// FileOnlyFields are the fields of files that record does not have, or has
// with another value, and the objects that it does not have. Both are builds
// of the same version and values.
func FileOnlyFields(files, record *Result) []Field

// package kubernetes

// FieldsOnlyIn are the fields of one build of an object that the other one
// does not have, or has with another value.
func FieldsOnlyIn(object, other *unstructured.Unstructured) []string

// package apply

// Request gets WithoutFiles, which makes the second build. Nil when the
// instance has no files.
WithoutFiles func(ctx context.Context) (*render.Result, error)
```

Example:

```text
$ opm instance apply
WARN the controller will not apply 1 field that only the files of shop set:
       Deployment/shop  .spec.template.spec.containers[name="web"].resources.limits.memory
     The ModuleInstance holds the module and its values only. Make this a setting of the module, or take it out of the files
[x] Instance updated
```

```text
$ opm instance diff
No other differences found
The controller will not apply 1 field that only the files of shop set:
  Deployment/shop  .spec.template.spec.containers[name="web"].resources.limits.memory
The ModuleInstance holds the module and its values only. Make this a setting of the module, or take it out of the files
```

## Risks / Trade-offs

- [The command builds twice] -> the module is in the cache by then, and only instances of the controller pay for it.
- [Who may not read the Platform builds with the catalogs that the files pin] -> both builds do, so the list is right, and the build already warns about the platform.
