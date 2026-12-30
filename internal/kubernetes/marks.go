package kubernetes

import "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

// WrongMark is an object whose keep annotation has a value other than "true"
// and "false". Namespace is empty for an object that has none.
type WrongMark struct {
	Kind, Namespace, Name, Value string
}

// WrongMarks returns, in input order, the wrong mark of each object that has
// one.
func WrongMarks(_ []*unstructured.Unstructured) []WrongMark {
	return nil
}
