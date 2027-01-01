package inventory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

// ownObject is a live object of the instance identity; keep is the value of
// its keep annotation, and empty leaves the annotation off.
func ownObject(kind, namespace, name, identity, keep string) *unstructured.Unstructured {
	obj := liveObject("v1", kind, namespace, name)
	obj.SetLabels(map[string]string{
		opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: identity, opmlabels.ModuleInstanceName: "demo",
	})
	if keep != "" {
		obj.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: keep})
	}
	return obj
}

// Without --delete-data a marked claim is a group of its own: it is not among
// the claims that --delete-data would delete, and never handed to the prune.
func TestPlanRemoval_SplitsOffMarkedClaims(t *testing.T) {
	const claimKind = "PersistentVolumeClaim"
	released := ownObject(claimKind, "default", "released", "uuid-1", "true")
	released.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI})
	client := newDynamicClient(
		ownObject(claimKind, "default", "marked", "uuid-1", "true"),
		ownObject(claimKind, "default", "misspelled", "uuid-1", "ture"),
		ownObject(claimKind, "default", "false", "uuid-1", "false"),
		ownObject(claimKind, "default", "plain", "uuid-1", ""),
		ownObject("Secret", "default", "secret", "uuid-1", "true"),
		released,
	)
	claim := func(name string) k8sinventory.Entry { return entry("", claimKind, "default", name) }
	secret := entry("", "Secret", "default", "secret")
	stale := []k8sinventory.Entry{claim("marked"), claim("misspelled"), claim("false"), claim("plain"), claim("released"), claim("gone"), secret}

	r := PlanRemoval(context.Background(), client, stale, false, false)

	assert.Equal(t, []k8sinventory.Entry{claim("marked"), claim("misspelled")}, r.Marked)
	assert.Equal(t, []k8sinventory.Entry{claim("false"), claim("plain")}, r.KeptClaims)
	assert.Equal(t, []k8sinventory.Entry{claim("released")}, r.Released, "whose it is comes before the mark")
	assert.Equal(t, []k8sinventory.Entry{secret}, r.Prunable, "the verdict of the prune holds every other kind")
}

// OwnedStale answers whose an object is, so the mark drops nothing: a Secret, a
// claim and a Namespace of the instance stay, and a marked object of another
// instance does not.
func TestOwnedStale_KeepsMarkedObjects(t *testing.T) {
	client := newDynamicClient(
		ownObject("Secret", "default", "marked", "uuid-1", "true"),
		ownObject("Secret", "default", "earlier", "uuid-0", "true"),
		ownObject("Secret", "default", "plain", "uuid-1", ""),
		ownObject("Secret", "default", "foreign", "uuid-other", "true"),
		ownObject("PersistentVolumeClaim", "default", "data", "uuid-1", "true"),
		ownObject("Namespace", "", "apps", "uuid-1", "true"),
		ownObject("Namespace", "", "theirs", "uuid-other", "true"),
	)
	stale := []k8sinventory.Entry{
		entry("", "Secret", "default", "marked"), entry("", "Secret", "default", "earlier"),
		entry("", "Secret", "default", "plain"), entry("", "Secret", "default", "foreign"),
		entry("", "PersistentVolumeClaim", "default", "data"),
		entry("", "Namespace", "", "apps"), entry("", "Namespace", "", "theirs"),
	}

	got := OwnedStale(context.Background(), client, stale, "uuid-1", "uuid-0")

	assert.Equal(t, []k8sinventory.Entry{stale[0], stale[1], stale[2], stale[4], stale[5]}, got)
}
