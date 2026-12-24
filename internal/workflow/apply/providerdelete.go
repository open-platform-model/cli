package apply

import (
	"context"
	"fmt"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/registration"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// claimDependentsRemain is the condition reason of a deletion the controller
// holds because instances use the provider.
const claimDependentsRemain = "DependentsRemain"

// ProviderUse is what deleting a provider instance would take from others.
type ProviderUse struct {
	// Claims are the TransformerRegistrations that name the instance as
	// their provider; none for an instance that is no provider.
	Claims []*unstructured.Unstructured
	// Users are the other instances, as <namespace>/<name>, that require a
	// contract one of the claims provides while the platform may serve it.
	Users []string
	// Unchecked says why the answer may be incomplete; empty when every
	// claim and every instance was read.
	Unchecked string
}

// CheckProviderUse reads the claims of the instance and who requires what they
// provide. The claims are the ones rec records and the one of the instance's
// conventional name, which an instance the CLI applies does not record. A read
// that RBAC denies leaves the answer incomplete; any other failed read is
// returned, so that nothing is deleted on a guess.
func CheckProviderUse(ctx context.Context, client *kubernetes.Client, rec *inventory.Record) (ProviderUse, error) {
	var use ProviderUse
	conventional := rec.Namespace + "." + rec.Name
	names := []string{conventional}
	recorded := false
	for _, e := range rec.Inventory.Entries {
		if inventory.IsRegistration(e.Group, e.Kind) {
			recorded = true
			if e.Name != conventional {
				names = append(names, e.Name)
			}
		}
	}

	var provided []string
	for _, name := range names {
		claim, err := client.ResourceClient(inventory.TransformerRegistrationGVR, "").Get(ctx, name, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			continue
		case apierrors.IsForbidden(err):
			// Most users may not read this cluster-scoped kind, and most
			// instances are no provider: only a recorded claim is worth a word.
			if recorded {
				use.Unchecked = fmt.Sprintf("reading TransformerRegistration %q was denied by RBAC", name)
			} else {
				output.Debug("cannot check whether the instance is a provider", "error", err)
			}
			continue
		case err != nil:
			return ProviderUse{}, fmt.Errorf("checking whether other instances use this one as a provider: reading TransformerRegistration %q: %w", name, err)
		}
		if !providedBy(claim, rec) {
			continue
		}
		use.Claims = append(use.Claims, claim)
		if serving(claim) {
			provides, _, _ := unstructured.NestedStringSlice(claim.Object, "spec", "provides") //nolint:errcheck // a wrong-typed field provides nothing
			provided = append(provided, provides...)
		}
	}
	if len(provided) == 0 {
		return use, nil
	}

	instances, unchecked, err := otherInstances(ctx, client, rec)
	if err != nil {
		return ProviderUse{}, err
	}
	if unchecked != "" {
		use.Unchecked = unchecked
	}
	use.Users = registration.Stranded(provided, instances).Instances
	return use, nil
}

// providedBy reports whether claim names rec as its provider.
func providedBy(claim *unstructured.Unstructured, rec *inventory.Record) bool {
	name, _, _ := unstructured.NestedString(claim.Object, "spec", "providerRef", "name")    //nolint:errcheck // a wrong-typed field names nobody
	ns, _, _ := unstructured.NestedString(claim.Object, "spec", "providerRef", "namespace") //nolint:errcheck // a wrong-typed field names nobody
	return name == rec.Name && ns == rec.Namespace
}

// serving reports whether instances may render against the claim: the
// controller accepted it and holds it, or it is active.
func serving(claim *unstructured.Unstructured) bool {
	active, _, _ := unstructured.NestedBool(claim.Object, "status", "active") //nolint:errcheck // a wrong-typed field reads as not active
	return active || slices.Contains(claim.GetFinalizers(), inventory.ClaimFinalizer)
}

// otherInstances lists every instance but rec with what it requires. A caller
// who may not list them in all namespaces gets the ones of rec's namespace,
// and the reason the list is incomplete.
func otherInstances(ctx context.Context, client *kubernetes.Client, rec *inventory.Record) ([]registration.Instance, string, error) {
	unchecked := ""
	list, err := client.ResourceClient(inventory.ModuleInstanceGVR, "").List(ctx, metav1.ListOptions{})
	if apierrors.IsForbidden(err) {
		unchecked = fmt.Sprintf("you may not list instances in all namespaces, so only namespace %q was checked", rec.Namespace)
		list, err = client.ResourceClient(inventory.ModuleInstanceGVR, rec.Namespace).List(ctx, metav1.ListOptions{})
		if apierrors.IsForbidden(err) {
			return nil, "you may not list instances, so none was checked", nil
		}
	}
	if err != nil {
		return nil, "", fmt.Errorf("checking whether other instances use this one as a provider: listing instances: %w", err)
	}

	var instances []registration.Instance
	for i := range list.Items {
		mi := &list.Items[i]
		if mi.GetName() == rec.Name && mi.GetNamespace() == rec.Namespace {
			continue
		}
		requires, _, _ := unstructured.NestedStringSlice(mi.Object, "status", "requiredContracts") //nolint:errcheck // a wrong-typed field requires nothing
		instances = append(instances, registration.Instance{Name: mi.GetNamespace() + "/" + mi.GetName(), Requires: requires})
	}
	return instances, unchecked, nil
}

// LeftClaim is a claim a delete could not remove.
type LeftClaim struct {
	Name string
	Err  error
}

// ReleaseClaims deletes the claims of a provider instance the CLI applies, so
// that nothing stays of the registration and the instance can be installed
// again. With release it also removes the controller's finalizer, which holds
// a claim while instances use it; without, the controller decides. It returns
// the names it removed and the ones that stay.
func ReleaseClaims(ctx context.Context, client *kubernetes.Client, claims []*unstructured.Unstructured, release bool) (removed []string, left []LeftClaim) {
	res := client.ResourceClient(inventory.TransformerRegistrationGVR, "")
	for _, claim := range claims {
		name := claim.GetName()
		if err := inventory.DeleteClaim(ctx, client, name); err != nil {
			left = append(left, LeftClaim{Name: name, Err: err})
			continue
		}
		if release {
			if err := inventory.ReleaseClaim(ctx, client, claim); err != nil {
				left = append(left, LeftClaim{Name: name, Err: err})
				continue
			}
		}
		if _, err := res.Get(ctx, name, metav1.GetOptions{}); err == nil {
			left = append(left, LeftClaim{Name: name})
			continue
		}
		removed = append(removed, name)
	}
	return removed, left
}

// HeldMessage is why the controller holds the deletion of a provider instance:
// the message of the DependentsRemain condition of the instance or of one of
// its claims; empty when neither says so.
func HeldMessage(ctx context.Context, client *kubernetes.Client, rec *inventory.Record, claims []*unstructured.Unstructured) string {
	if current, err := inventory.GetRecord(ctx, client, rec.Name, rec.Namespace); err == nil && current != nil {
		if ready := current.ReadyCondition(); ready != nil && ready.Reason == claimDependentsRemain {
			return ready.Message
		}
	}
	for _, claim := range claims {
		live, err := client.ResourceClient(inventory.TransformerRegistrationGVR, "").Get(ctx, claim.GetName(), metav1.GetOptions{})
		if err != nil {
			continue
		}
		conditions, _, _ := unstructured.NestedSlice(live.Object, "status", "conditions") //nolint:errcheck // no conditions says nothing
		for _, c := range conditions {
			if m, ok := c.(map[string]any); ok && m["reason"] == claimDependentsRemain {
				message, _ := m["message"].(string) //nolint:errcheck // a wrong-typed message reads as empty
				return message
			}
		}
	}
	return ""
}
