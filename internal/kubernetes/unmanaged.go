package kubernetes

import (
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// LeftAlone is what an apply leaves alone on one object, because the object
// names it in opmodel.dev/unmanaged-fields.
type LeftAlone struct {
	Kind, Namespace, Name string
	// Fields differ from the module and keep the value of the cluster.
	Fields []string
	// Ignored are the lines that name no field that can be left alone.
	Ignored []string
}

// Lines words the fields, a line for each.
func (l LeftAlone) Lines() []string { return nil }

// Warnings words the lines that were ignored.
func (l LeftAlone) Warnings() []string { return nil }

// leaveUnmanaged is what the apply of rendered over live sends, and what it
// leaves alone. live is nil for an object that does not exist.
func leaveUnmanaged(rendered, _ *unstructured.Unstructured) (*unstructured.Unstructured, LeftAlone) {
	return rendered, LeftAlone{}
}
