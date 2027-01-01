# Design

## Context

`handoff.ToController` and `ToCLI` write the owner after two checks only: the instance is not being deleted, and the CLI is not older than the controller.

## Goals / Non-Goals

**Goals:** nothing in the running app changes by a move unless the person has seen and accepted it. Everything that is known to end badly is refused before the first write.

**Non-Goals:** the rights of the ServiceAccount, the annotations of the Namespace and fields that OPM is told to leave alone. Each is a change of its own. Writing files: `--to cli` changes only who owns the instance.

## Research & Decisions

### What the running app is compared with

**Options considered**:
1. The digest of the last apply. It says whether the build is the same one, and nothing about a change by hand.
2. A build from the ModuleInstance alone, sent as a server-side dry run of the apply by `opm-cli`, compared field by field with the live object.

**Decision**: 2. **Rationale**: it is what the controller will build, and the API server itself fills in defaults and normal forms, so they are no difference. Tried with five modules, from 2 to 42 objects: an app that nobody touched shows none.

### Where a difference comes from

**Context**: a change by hand may be accepted. A field that the files of the instance ask for may not, since the next apply of the CLI would bring it back and the controller never would.
**Decision**: the managed fields tell. A field that `opm-cli` applied and the build does not have, or has with another value, came from the files. Every other difference is a change by hand: a write by another program takes the field from `opm-cli`. When the digest of the build is the one of the last apply, no field came from the files, and nothing is asked of the managed fields. **Consequence**: a platform that moved to another catalog since the last apply looks like a change in the files. The message says to run `opm instance apply` first.

### What is no difference

An object that the instance tracks and the build does not have counts as one, because the controller removes it. Three do not count: a PersistentVolumeClaim, unless `spec.dataPolicy` is `Delete`, and a Namespace or CustomResourceDefinition, which the controller leaves. With `spec.prune: false` it removes nothing at all, so none counts. A `TransformerRegistration` is missing before each move, because the CLI never registers a provider: the command says that the controller will. A finished task that did not change, and one that the cluster cleaned up, are none either.

### What nobody can tell

**Decision**: a check that gets no answer stops the move with the exit code of the failed request, and is never taken as passed. Two things only warn, because a person with rights in one namespace could else move nothing: the Deployment of the controller may not be read, and a dry run may not be sent. The comparison then uses only the fields that the build has. Without the right to read the Platform the build takes the catalogs that the module names, and the command warns that the controller may have others.

### How a record shows that Git writes it

**Decision**: the labels and annotations that Flux and Argo CD set on what they apply, and their field managers. Nothing is asked of either. An instance that the CLI has already is not refused: there the command only removes a finalizer.

## Interfaces

```go
// package render
// FromRecord builds an app from its ModuleInstance alone.
func FromRecord(ctx context.Context, opts RecordOpts) (*Result, error)

type RecordOpts struct {
	Record          *inventory.Record
	ModuleVersion   string         // empty: the one of Record
	Values          map[string]any // nil: those of Record
	RuntimeName     string         // empty: that of the CLI
	ClusterPlatform platform.ClusterPlatformGetter
	K8sConfig       *config.ResolvedKubernetesConfig
	Config          *config.GlobalConfig
}

// Field is a field of an object, or the whole object when Path is empty. It
// never holds a value. Path has the form that kubectl prints in a conflict:
// .spec.template.spec.containers[name="web"].resources
type Field struct{ Group, Kind, Namespace, Name, Path string }

// FileOnlyFieldsOf are the fields of running that the CLI applied and that the
// build from the record does not give.
func FileOnlyFieldsOf(running []*unstructured.Unstructured, record *Result) []Field

// package inventory
// GitWriter is "Flux" or "Argo CD" when that program writes the record, else
// empty.
func GitWriter(rec *Record) string

// package handoff
// BuildRecord is render.FromRecord. A variable so that tests need no registry.
var BuildRecord = render.FromRecord

// Request gets: Build func(context.Context) (*render.Result, error), Force and
// DryRun bool, and Checked func(Check), which is called once for each check.
type Check struct {
	State CheckState // CheckPassed, CheckAccepted, CheckWarned, CheckRefused
	Text  string
	Lines []string
}
```

Example:

```text
$ opm instance handoff shop -n shop --to controller --service-account shop-applier
[x] the controller runs
[x] the module is in the registry
[ ] the app differs from what the module describes
      Deployment/shop  .spec.replicas  2 -> 1
Nothing was changed. To accept the differences, repeat the command with --force.
```

## Risks / Trade-offs

- [An app with an autoscaler differs in the number of copies] -> `--force`, until an object can name the fields that OPM leaves alone.
- [A value of a Secret in the output] -> the values of a Secret are never printed, only the field.
- [The app changes between the check and the write] -> the write fails when the ModuleInstance changed. A change of an object in these seconds is not seen.
