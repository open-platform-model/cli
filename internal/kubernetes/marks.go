package kubernetes

import (
	"context"
	"slices"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// WrongMark is an object whose keep annotation has a value other than "true"
// and "false". Namespace is empty for an object that has none.
type WrongMark struct {
	Kind, Namespace, Name, Value string

	// InModule reports that only the module writes the value: the object
	// keeps the mark that somebody set by hand.
	InModule bool
}

// WrongMarks returns, in input order, the wrong mark of each object that has
// one.
func WrongMarks(objects []*unstructured.Unstructured) []WrongMark {
	var wrong []WrongMark
	for _, obj := range objects {
		if value, invalid := ownership.InvalidKeep(obj.GetAnnotations()); invalid {
			wrong = append(wrong, WrongMark{Kind: obj.GetKind(), Namespace: obj.GetNamespace(), Name: obj.GetName(), Value: value})
		}
	}
	return wrong
}

// withoutOverwrittenMark is rendered as an apply sends it over live: without
// the keep annotation when that would take over a mark that somebody set by
// hand. rendered is not changed.
func withoutOverwrittenMark(rendered, live *unstructured.Unstructured) *unstructured.Unstructured {
	if !fieldowner.KeepSetByHand(fieldowner.Input{Live: live, Rendered: rendered, Managers: runtimeManagers}) {
		return rendered
	}
	obj := rendered.DeepCopy()
	unstructured.RemoveNestedField(obj.Object, "metadata", "annotations", opmlabels.AnnotationKeep)
	return obj
}

// asSent is what an apply of the object of the module sends over live: without
// the keep annotation when somebody marked the object by hand, and with the
// fields that the object names as unmanaged at their value in the cluster.
// named reports that it names some; left is what there is to say about them.
func asSent(module, live *unstructured.Unstructured) (send *unstructured.Unstructured, left LeftAlone, named bool) {
	marked := withoutOverwrittenMark(module, live)
	send, left = leaveUnmanaged(marked, live)
	return send, left, send != marked
}

// leftOutMark is the wrong value that the module writes and that the apply of
// module over live leaves out, because somebody marked the object by hand. When
// the mark in the cluster is wrong too, that one is reported instead.
func leftOutMark(module, live *unstructured.Unstructured) []WrongMark {
	wrong := WrongMarks([]*unstructured.Unstructured{module})
	if len(wrong) == 0 || len(WrongMarks([]*unstructured.Unstructured{live})) > 0 || withoutOverwrittenMark(module, live) == module {
		return nil
	}
	wrong[0].InModule = true
	return wrong
}

// SetsKeep reports whether one of objects carries the keep annotation,
// whatever its value is.
func SetsKeep(objects []*unstructured.Unstructured) bool {
	return slices.ContainsFunc(objects, func(obj *unstructured.Unstructured) bool {
		_, set := obj.GetAnnotations()[opmlabels.AnnotationKeep]
		return set
	})
}

// markAfterApply is the object to look at for the mark that rendered has after
// an apply when no dry run says it: the render, and live for an annotation
// that the render does not set and that somebody set by hand. One of an earlier
// version of the module goes with the apply.
func markAfterApply(rendered, live *unstructured.Unstructured) *unstructured.Unstructured {
	if _, set := rendered.GetAnnotations()[opmlabels.AnnotationKeep]; set {
		return rendered
	}
	unmarked := rendered.DeepCopy()
	if err := unstructured.SetNestedField(unmarked.Object, "false", "metadata", "annotations", opmlabels.AnnotationKeep); err != nil {
		return live
	}
	if ownership.MarkedKeep(live.GetAnnotations()) && withoutOverwrittenMark(unmarked, live) == unmarked {
		return rendered
	}
	return live
}

// answeredMark is the object to look at for the mark that rendered has after an
// apply whose dry run gave answer. The dry run leaves what the apply takes off
// together with the fields of the other OPM runtime.
func answeredMark(answer, rendered, live *unstructured.Unstructured) *unstructured.Unstructured {
	if after := markAfterApply(rendered, live); after == rendered {
		return rendered
	}
	return answer
}

// WrongMarksAfterTakeOver returns the wrong marks that the refused objects of
// a dry run have once the apply took over what stands in its way. An object
// that cannot be read counts as rendered.
func WrongMarksAfterTakeOver(ctx context.Context, client *Client, refused *ApplyResult) []WrongMark {
	var leftOut []WrongMark
	after := make([]*unstructured.Unstructured, 0, len(refused.Errors))
	for i := range refused.Errors {
		obj := refused.Errors[i].Object
		if live, err := fetchLiveState(ctx, client, obj); err == nil {
			leftOut = append(leftOut, leftOutMark(obj, live)...)
			obj = markAfterApply(withoutOverwrittenMark(obj, live), live)
		}
		after = append(after, obj)
	}
	return append(WrongMarks(after), leftOut...)
}
