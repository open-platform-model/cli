package inventory

import (
	"slices"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/revisions"
)

// Inventory is the status.inventory block the CLI records on a
// ModuleInstance: the current set of objects the instance owns, with the
// summary fields beside it. It carries no struct tags; wire.go maps it to the
// CRD's field names.
type Inventory struct {
	// Revision increments on every successful apply.
	Revision int
	// Digest is the library's inventory digest of Entries
	// (k8sinventory.Digest).
	Digest string
	// Count is len(Entries).
	Count int
	// Entries are the owned objects.
	Entries []k8sinventory.Entry
}

// Record is the CLI's view of an instance's persisted inventory, backed by the
// ModuleInstance CR: the
// instance identity lives in metadata, module identity in spec.module, the UUID
// in status.instanceUUID, and ownership in spec.owner.
type Record struct {
	// Name and Namespace are the CR's metadata identity.
	Name      string
	Namespace string

	// UID is the CR's metadata.uid, which its events name.
	UID string

	// ResourceVersion is the CR's metadata.resourceVersion at the read. A
	// write or delete that carries it fails when the CR changed since.
	ResourceVersion string

	// Terminating reports that the CR is being deleted and a finalizer holds
	// it: what is written to it now is lost when the finalizer goes.
	Terminating bool

	// Finalizers are the CR's metadata.finalizers. CleanupFinalizer among
	// them says that the controller has taken the instance over: without it a
	// delete of the CR removes nothing but the CR.
	Finalizers []string

	// Owner is the CR's spec.owner marker ("cli", "controller", or empty). An
	// empty value on an existing CR means controller-managed by the controller's
	// defaulting contract; see ResolveOwnership.
	Owner string

	// ModulePath and ModuleVersion are the CR's spec.module reference.
	ModulePath    string
	ModuleVersion string

	// SpecValues is the CR's spec.values block — the unified values the last
	// apply consumed, recorded so a future ownership transfer can replay them
	// against the registry-resolved module (enhancement 0006).
	SpecValues map[string]any

	// Prune reports whether the controller deletes the instance's objects,
	// when the CR is removed and when the module no longer renders them. It is
	// the answer that counts, from status.prune and spec.prune; PruneReason
	// says what decided it. The CLI writes neither: it reads them so that a
	// command can say what will actually happen.
	Prune bool

	// SpecPrune is the CR's spec.prune, nil when it is not set.
	SpecPrune *bool

	// PruneReport is the CR's status.prune, nil for a controller that does not
	// report it. Such a controller knows no annotation of a Namespace either.
	PruneReport *PruneReport

	// PruneReportDue says that the ModuleInstance CRD has status.prune, so
	// that a missing report means that the controller has not looked at the
	// instance yet. No read of the record sets it: JudgePrune does, or a caller
	// that has read the CRD.
	PruneReportDue bool

	// PruneOutdated says that the namespace no longer has the annotation that
	// PruneReport was made from. ComparePrune sets it.
	PruneOutdated bool

	// pruneMark is opmodel.dev/prune as the namespace has it now, nil when it
	// was not read. ComparePrune sets it.
	pruneMark *opmlabels.NamespaceMark

	// DataPolicy is the CR's spec.dataPolicy as it is written, empty when the
	// field is absent. The controller reads it to decide whether a prune or a
	// deletion removes PersistentVolumeClaims: only "Delete" removes them. The
	// CLI does not write this field and does not interpret it here; it reads
	// it so a controller-owned delete can report what will actually happen.
	DataPolicy string

	// InstanceUUID is the CR's status.instanceUUID.
	InstanceUUID string

	// PreviousInstanceUUID is the CR's status.previousInstanceUUID: the
	// identity before InstanceUUID, while objects may still carry it.
	PreviousInstanceUUID string

	// ServiceAccountName is the CR's spec.serviceAccountName: the account as
	// which the controller applies the instance.
	ServiceAccountName string

	// Suspended is the CR's spec.suspend: the controller applies nothing.
	Suspended bool

	// gitWriter is what GitWriter returns.
	gitWriter string

	// Inventory is the CR's status.inventory block.
	Inventory Inventory

	// LastApplied* mirror the CLI-owned status digest set.
	LastAppliedRenderDigest string
	LastAppliedSourceDigest string
	LastAppliedConfigDigest string
	LastAppliedAt           string

	// RequiredContracts is the CR's status.requiredContracts.
	RequiredContracts []string

	// LastAppliedVersion is the CR's status.lastAppliedVersion: the module
	// version the controller last applied. Controller-written.
	LastAppliedVersion string

	// Tasks is the CR's status.tasks, the record of applied tasks.
	Tasks []Task

	// ExpiringJobs are the Jobs of the last CLI apply that the cluster
	// deletes after they finish (AnnotationExpiringJobs).
	ExpiringJobs []string

	// Revisions is the CR's status.revisions: the versions of the instance
	// that were applied, the newest last. Their values are those of a user.
	Revisions []revisions.Revision

	// RevisionHistoryLimit is the CR's spec.revisionHistoryLimit, nil when it is
	// not set. The CLI does not write this field. RevisionLimit reads it.
	RevisionHistoryLimit *int64

	// SourceLocal reflects the render-provenance annotation
	// (module-instance.opmodel.dev/source: local) on the CR.
	SourceLocal bool

	// Generation is the CR's metadata.generation — the spec revision the API
	// server assigned. Compared against ObservedGeneration to tell whether the
	// controller has caught up with the latest write.
	Generation int64

	// ObservedGeneration is the CR's status.observedGeneration: the generation
	// the controller last reconciled. Controller-written; the CLI only reads it.
	ObservedGeneration int64

	// Conditions is the CR's status.conditions block, controller-written. The
	// CLI reads it to report reconcile outcomes (see ReadyFor).
	Conditions []Condition
}

// ControllerHolds reports that the controller's cleanup finalizer holds the
// record: a delete of the CR then waits for the controller's prune.
func (r *Record) ControllerHolds() bool {
	return slices.Contains(r.Finalizers, CleanupFinalizer)
}

// ChangedSince reports whether another command wrote the inventory between
// the read of read, nil when no record existed, and the read of r. A record
// that was deleted and created again counts as changed. A write that leaves
// the inventory as it was does not.
func (r *Record) ChangedSince(read *Record) bool {
	if read != nil && read.UID != "" && r.UID != "" && read.UID != r.UID {
		return true
	}
	if r.Inventory.Revision == 0 && len(r.Inventory.Entries) == 0 {
		return false
	}
	return read == nil || r.Inventory.Revision != read.Inventory.Revision || r.Inventory.Digest != read.Inventory.Digest
}
