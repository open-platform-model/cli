package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

// ClusterPlatformGetterFor returns a ClusterPlatformGetter that reads the
// singleton cluster Platform CR via the dynamic client. NotFound and
// Forbidden are reported as warn-fallback conditions, not errors (enhancement 0006).
//
// The whole document is returned, spec and status undecoded: the effective
// registry the controller recorded lives on status, and resolution generates
// from it in preference to the spec (DecodeCR).
func ClusterPlatformGetterFor(dyn dynamic.Interface) ClusterPlatformGetter {
	return func(ctx context.Context) (*ClusterPlatform, string, error) {
		plat, err := dyn.Resource(inventory.PlatformGVR).Get(ctx, inventory.PlatformSingletonName, metav1.GetOptions{})
		if err != nil {
			switch {
			case apierrors.IsNotFound(err):
				return nil, "no Platform CR in the cluster", nil
			case apierrors.IsForbidden(err):
				return nil, deniedReason, nil
			default:
				return nil, "", err
			}
		}
		spec, found, err := unstructured.NestedMap(plat.Object, "spec")
		if err != nil || !found {
			return nil, "", fmt.Errorf("cluster Platform %q has no readable spec", plat.GetName())
		}
		// A Platform no controller has reconciled carries no status; that is
		// the solo-cluster case, not an error (DecodeCR returns no
		// effective registry and resolution falls back to the spec).
		status, found, err := unstructured.NestedMap(plat.Object, "status")
		if err != nil || !found {
			status = nil
		}
		return &ClusterPlatform{
			Name:       plat.GetName(),
			Generation: plat.GetGeneration(),
			Spec:       spec,
			Status:     status,
		}, "", nil
	}
}

// platformWriteOutcome is what the write-if-absent create actually did, so
// each caller narrates its own provenance instead of inheriting another
// caller's message.
type platformWriteOutcome int

const (
	// platformWriteUnset is the zero value, returned only beside an error.
	platformWriteUnset platformWriteOutcome = iota
	platformCreated
	platformAlreadyPresent
	platformWriteForbidden
)

// createClusterPlatform performs the write-if-absent create itself and
// reports the outcome without printing. The contract lives here and is
// identical for every caller: a plain create with field manager opm-cli,
// never SSA and never update, AlreadyExists as success-noop, Forbidden as a
// non-fatal outcome the caller reports in its own words.
func createClusterPlatform(ctx context.Context, dyn dynamic.Interface, spec Spec) (platformWriteOutcome, error) {
	// The CR keeps the name in metadata; the singleton's name is fixed.
	specRaw, err := json.Marshal(wireFromSpec(spec))
	if err != nil {
		return platformWriteUnset, fmt.Errorf("encoding Platform spec: %w", err)
	}
	var specObj map[string]any
	if err := json.Unmarshal(specRaw, &specObj); err != nil {
		return platformWriteUnset, fmt.Errorf("encoding Platform spec: %w", err)
	}

	doc := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": inventory.GroupOpmodel + "/" + inventory.VersionV1Alpha1,
		"kind":       inventory.KindPlatform,
		"metadata": map[string]any{
			"name": inventory.PlatformSingletonName,
		},
		"spec": specObj,
	}}

	_, err = dyn.Resource(inventory.PlatformGVR).Create(ctx, doc, metav1.CreateOptions{
		FieldManager: opmlabels.ManagedByCLI, // "opm-cli"
	})
	switch {
	case err == nil:
		return platformCreated, nil
	case apierrors.IsAlreadyExists(err):
		// The API server's name-uniqueness check is the synchronization
		// primitive (enhancement 0006): a concurrent create won the race — success-noop.
		return platformAlreadyPresent, nil
	case apierrors.IsForbidden(err):
		return platformWriteForbidden, nil
	default:
		return platformWriteUnset, fmt.Errorf("creating cluster Platform: %w", err)
	}
}

// defaultPlatformType is the informational discriminator a seeded Platform
// carries; the CRD requires the field to be non-empty and nothing matches on
// its value.
const defaultPlatformType = "kubernetes"

// EnsureClusterPlatform seeds the singleton cluster Platform with the
// subscriptions of seed, write-if-absent (enhancement 0006): plain create with
// field manager opm-cli, never SSA, never update, an existing Platform left
// untouched, a Forbidden create degraded to a warning. The seed was resolved
// from the registry, so the reporting names each catalog coordinate that was
// pinned, and each major that a created Platform does not have. It is the only
// Platform write the CLI makes.
func EnsureClusterPlatform(ctx context.Context, dyn dynamic.Interface, seed Seed) error {
	spec := Spec{
		Name:    inventory.PlatformSingletonName,
		Type:    defaultPlatformType,
		Entries: seed.Entries,
	}

	outcome, err := createClusterPlatform(ctx, dyn, spec)
	if err != nil {
		return err
	}
	coordinates := make([]string, 0, len(seed.Entries))
	for _, e := range seed.Entries {
		coordinates = append(coordinates, e.Path+" "+e.Version)
	}
	switch outcome {
	case platformCreated:
		output.Info("seeded cluster Platform subscribed to " + strings.Join(coordinates, " and "))
		for _, l := range seed.LeftOut {
			output.Warn(fmt.Sprintf("the cluster Platform does not have %s: %s. To add it, put it in spec.registry of the Platform", l.Path, l.Reason))
		}
	case platformAlreadyPresent:
		output.Info("cluster Platform already exists; left untouched")
	case platformWriteForbidden:
		output.Warn("could not create the cluster Platform (create denied by RBAC); the controller is installed but has no Platform to reconcile")
	case platformWriteUnset:
		// Unreachable: the zero value is only ever returned beside an error.
	}
	return nil
}

// deniedReason is the getter's answer for a Platform read that RBAC refused.
const deniedReason = "reading the Platform CR was denied by RBAC"
