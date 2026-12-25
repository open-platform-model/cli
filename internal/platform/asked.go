package platform

import (
	"context"
	"fmt"
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// claimFinalizer holds a deleted claim that still contributes its catalog.
const claimFinalizer = inventory.ClaimFinalizer

// Refusal is the controller's refusal of the Platform's present spec.
type Refusal struct {
	Reason  string
	Message string
	// Building is the identity of the package the controller built last,
	// which renders still use; empty when it built none.
	Building string
}

// AskedPlatform is doc with a spec that holds everything the Platform asks
// for: its subscriptions and the catalog of each active claim the spec does
// not name, as the controller puts them together. A caller who may not list
// the claims gets those the controller recorded on the status instead.
func AskedPlatform(ctx context.Context, dyn dynamic.Interface, doc *ClusterPlatform) (*ClusterPlatform, error) {
	claims, err := activeClaims(ctx, dyn)
	if apierrors.IsForbidden(err) {
		output.Warn("you may not list TransformerRegistrations; checking with the registered catalogs the controller recorded last")
		claims, err = recordedClaims(doc)
	}
	if err != nil {
		return nil, fmt.Errorf("reading the registered catalogs: %w", err)
	}

	spec := runtime.DeepCopyJSON(doc.Spec)
	registry, ok := spec["registry"].(map[string]any)
	if !ok {
		registry = map[string]any{}
		spec["registry"] = registry
	}
	for _, claim := range claims {
		if _, subscribed := registry[claim.Path]; !subscribed {
			registry[claim.Path] = map[string]any{"version": claim.Version, "enable": true}
		}
	}
	asked := *doc
	asked.Spec, asked.Asked = spec, true
	return &asked, nil
}

// activeClaims is the catalog of each accepted and active claim, in name
// order. A cluster without the claim's CRD has none.
func activeClaims(ctx context.Context, dyn dynamic.Interface) ([]Entry, error) {
	list, err := dyn.Resource(inventory.TransformerRegistrationGVR).List(ctx, metav1.ListOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return nil, nil
	case err != nil:
		return nil, err
	}
	slices.SortFunc(list.Items, func(a, b unstructured.Unstructured) int { return strings.Compare(a.GetName(), b.GetName()) })
	var entries []Entry
	for i := range list.Items {
		claim := &list.Items[i]
		accepted, _, _ := unstructured.NestedBool(claim.Object, "status", "accepted") //nolint:errcheck // unjudged reads as not accepted
		active, _, _ := unstructured.NestedBool(claim.Object, "status", "active")     //nolint:errcheck // unjudged reads as not active
		leaving := claim.GetDeletionTimestamp() != nil && !slices.Contains(claim.GetFinalizers(), claimFinalizer)
		if !accepted || !active || leaving {
			continue
		}
		catalog, _, _ := unstructured.NestedString(claim.Object, "spec", "catalog") //nolint:errcheck // required by the CRD
		version, _, _ := unstructured.NestedString(claim.Object, "spec", "version") //nolint:errcheck // required by the CRD
		entries = append(entries, Entry{Path: catalog, Version: strings.TrimPrefix(version, "v"), Enable: true})
	}
	return entries, nil
}

// recordedClaims is the registered catalogs of the package the controller
// built last.
func recordedClaims(doc *ClusterPlatform) ([]Entry, error) {
	_, eff, err := DecodeCR(doc)
	if err != nil || eff == nil {
		return nil, err
	}
	var entries []Entry
	for _, e := range eff.Entries {
		if eff.Sources[e.Path] == EntrySourceRegistration {
			entries = append(entries, e)
		}
	}
	return entries, nil
}

// RefusalOf is the controller's refusal of the Platform as it now stands, nil
// when it did not refuse it or has not judged this generation yet.
func RefusalOf(doc *ClusterPlatform) *Refusal {
	conditions, _, _ := unstructured.NestedSlice(doc.Status, "conditions") //nolint:errcheck // no status is no refusal
	for _, c := range conditions {
		condition, ok := c.(map[string]any)
		if !ok || condition["type"] != readyConditionType || condition["status"] != conditionFalse {
			continue
		}
		observed, found, _ := unstructured.NestedInt64(condition, "observedGeneration") //nolint:errcheck // read again from the status below
		if !found {
			observed, _, _ = unstructured.NestedInt64(doc.Status, "observedGeneration") //nolint:errcheck // none reads as this generation
		}
		if observed != 0 && observed < doc.Generation {
			return nil
		}
		reason, _ := condition["reason"].(string)                                  //nolint:errcheck // absent reads as empty
		message, _ := condition["message"].(string)                                //nolint:errcheck // absent reads as empty
		building, _, _ := unstructured.NestedString(doc.Status, "packageIdentity") //nolint:errcheck // none built yet
		return &Refusal{Reason: reason, Message: message, Building: building}
	}
	return nil
}
