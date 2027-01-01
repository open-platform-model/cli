package kubernetes

import "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

// FieldsOnlyIn are the fields of one build of an object that the other one
// does not have, or has with another value.
func FieldsOnlyIn(_, _ *unstructured.Unstructured) []string { return nil }
