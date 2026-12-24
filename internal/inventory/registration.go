package inventory

import (
	"slices"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// IsRegistration reports whether the group and kind name a
// TransformerRegistration. Only the controller registers a provider, so an
// apply that the CLI executes leaves every one out.
func IsRegistration(group, kind string) bool {
	return group == GroupOpmodel && kind == KindTransformerRegistration
}

// RegistrationServes reports whether the platform takes the catalog of a
// stored registration now. A deleted one stays, and serves, while the
// controller's finalizer holds it.
func RegistrationServes(obj *unstructured.Unstructured) bool {
	//nolint:errcheck // a wrong-typed status reads as not active, as an absent one does
	active, _, _ := unstructured.NestedBool(obj.Object, "status", "active")
	released := obj.GetDeletionTimestamp() != nil && !slices.Contains(obj.GetFinalizers(), ClaimFinalizer)
	return active && !released
}
