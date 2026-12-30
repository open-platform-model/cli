package kubernetes

import (
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// WrongMark is an object whose keep annotation has a value other than "true"
// and "false". Namespace is empty for an object that has none.
type WrongMark struct {
	Kind, Namespace, Name, Value string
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

// markAfterApply is the object to look at for the mark that rendered has after
// an apply when no dry run says it: the render, and live for an annotation
// that the render does not set.
func markAfterApply(rendered, live *unstructured.Unstructured) *unstructured.Unstructured {
	if _, set := rendered.GetAnnotations()[opmlabels.AnnotationKeep]; set {
		return rendered
	}
	return live
}
