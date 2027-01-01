package inventory

import (
	"context"
	"fmt"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// What decides whether the controller deletes, as status.prune.from names it.
const (
	PruneFromSpec      = "Spec"
	PruneFromNamespace = "Namespace"
	PruneFromDefault   = "Default"
)

// PruneReport is the CR's status.prune: what the controller says that it does
// with the objects of the instance, and why.
type PruneReport struct {
	// Value reports whether the controller deletes them.
	Value bool
	// From is what decided: one of the PruneFrom constants.
	From string
	// Message says what is wrong with an annotation whose value is not allowed.
	Message string
}

// ComparePrune holds the report against the annotations that the namespace has
// now, and decides Prune anew. The controller reports a changed annotation a
// moment later, and the generation of the instance does not show it. A report
// that is due and missing leaves the annotations to decide. Marks that could
// not be read are not compared.
func (r *Record) ComparePrune(marks NamespaceMarks) {
	if r.PruneReport == nil && !r.PruneReportDue {
		return
	}
	if marks.Namespace != "" {
		r.pruneMark = &marks.Prune
		switch {
		case r.PruneReport == nil:
		case !marks.Prune.Set:
			r.PruneOutdated = r.PruneReport.From == PruneFromNamespace
		default:
			r.PruneOutdated = r.PruneReport.Value != marks.Prune.Value
		}
	}
	r.Prune, _ = r.decidePrune()
}

// JudgePrune is ComparePrune for a caller that has not read the ModuleInstance
// CRD. When the record has no report, it reads from the CRD whether one is
// due; a CRD that cannot be read says no.
func (r *Record) JudgePrune(ctx context.Context, client *kubernetes.Client, marks NamespaceMarks) {
	if r.PruneReport == nil && !r.specKeeps() {
		r.PruneReportDue = pruneReportDue(ctx, client)
	}
	r.ComparePrune(marks)
}

func pruneReportDue(ctx context.Context, client *kubernetes.Client) bool {
	if client == nil {
		return false
	}
	crd, err := readModuleInstanceCRD(ctx, client)
	if err != nil || crd == nil {
		return false
	}
	has, err := ModuleInstanceCRDHasField(crd, "status", "prune")
	return err == nil && has
}

// PruneUnsettled reports that the controller has not looked at the last change
// of the instance or of its namespace, or not at the instance at all, so that
// what counts now is not known. A spec.prune that says no counts at once.
func (r *Record) PruneUnsettled() bool {
	if r.specKeeps() {
		return false
	}
	if r.PruneReport == nil {
		return r.PruneReportDue
	}
	return r.PruneOutdated || r.ObservedGeneration < r.Generation
}

// MayPrune reports whether a delete can remove the objects of the instance:
// the controller says so, or has not looked at the last change yet.
func (r *Record) MayPrune() bool { return r.Prune || r.PruneUnsettled() }

// PruneDecidedBy is what decided Prune: one of the PruneFrom constants, or
// empty when the report is too old to tell.
func (r *Record) PruneDecidedBy() string {
	_, by := r.decidePrune()
	return by
}

// PruneMessage says what is wrong with the annotation on the namespace, also
// when it did not decide; empty when nothing is.
func (r *Record) PruneMessage() string {
	if r.PruneReport == nil {
		return ""
	}
	return r.PruneReport.Message
}

// PruneReason says in words what decided Prune: spec.prune, the annotation
// opmodel.dev/prune with its namespace, or the default of the controller.
func (r *Record) PruneReason() string {
	switch r.PruneDecidedBy() {
	case PruneFromNamespace:
		subject := fmt.Sprintf("the annotation %s on the namespace %s", opmlabels.AnnotationPrune, r.Namespace)
		wrong := r.PruneMessage() != ""
		if r.pruneMark != nil && r.PruneUnsettled() {
			wrong = r.pruneMark.Invalid
		}
		if wrong {
			return subject + " has a value that is not allowed"
		}
		return fmt.Sprintf("%s is %q", subject, fmt.Sprint(r.Prune))
	case PruneFromDefault:
		if r.Prune {
			return "the controller deletes by default and spec.prune does not say otherwise"
		}
		return "spec.prune is not set and the controller keeps the resources by default"
	case PruneFromSpec:
		switch {
		case r.Prune:
			return "spec.prune is set"
		case r.specKeeps():
			return "spec.prune is false"
		default:
			return "spec.prune is not set"
		}
	default:
		return "the controller has not looked at the last change yet"
	}
}

func (r *Record) specKeeps() bool { return r.SpecPrune != nil && !*r.SpecPrune }

// decidePrune is whether the controller deletes, and what decided it. A
// controller without status.prune reads spec.prune alone. While the report is
// older than the spec, it gives the answer that the controller will most
// likely reach, and a yes when that cannot be told.
func (r *Record) decidePrune() (value bool, by string) {
	specDeletes := r.SpecPrune != nil && *r.SpecPrune
	report := r.PruneReport
	switch {
	case r.specKeeps():
		return false, PruneFromSpec
	case report == nil && !r.PruneReportDue:
		return specDeletes, PruneFromSpec
	case !r.PruneUnsettled():
		return report.Value, report.From
	case r.pruneMark != nil:
		return r.decideByMark(specDeletes)
	case report != nil && report.From == PruneFromNamespace && !report.Value:
		return false, PruneFromNamespace
	case specDeletes:
		return true, PruneFromSpec
	case report == nil:
		return true, ""
	case report.From == PruneFromNamespace, report.From == PruneFromDefault:
		return report.Value, report.From
	default:
		return true, ""
	}
}

// decideByMark is decidePrune for a report that is out of date, when the
// annotation that the namespace has now is known. It follows the order of the
// controller. The default is known only when it decided the last report. With
// no report yet, a controller older than the CRD can still run: it follows
// spec.prune and does not know the annotation, so a no is no promise then.
func (r *Record) decideByMark(specDeletes bool) (value bool, by string) {
	switch {
	case r.PruneReport == nil && specDeletes && r.pruneMark.Set && !r.pruneMark.Value:
		return true, ""
	case r.pruneMark.Set && !r.pruneMark.Value:
		return false, PruneFromNamespace
	case specDeletes:
		return true, PruneFromSpec
	case r.pruneMark.Set:
		return true, PruneFromNamespace
	case r.PruneReport != nil && r.PruneReport.From == PruneFromDefault:
		return r.PruneReport.Value, PruneFromDefault
	default:
		return true, ""
	}
}
