package instance

import (
	"context"
	"testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// diffOrphans diffs an empty render against an instance that tracks a
// ConfigMap and a PersistentVolumeClaim.
func diffOrphans(t *testing.T, owner string, flags removalFlags) string {
	t.Helper()
	cm := trackedConfigMap("web")
	cm.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI})
	claim := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "PersistentVolumeClaim",
		"metadata": map[string]any{"name": "data", "namespace": "apps", "labels": map[string]any{
			opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceName: "demo",
		}},
	}}
	mi := moduleInstanceObj("apps", "demo")
	require.NoError(t, unstructured.SetNestedSlice(mi.Object, []any{
		map[string]any{"kind": "ConfigMap", "namespace": "apps", "name": "web", "v": "v1"},
		map[string]any{"kind": "PersistentVolumeClaim", "namespace": "apps", "name": "data", "v": "v1"},
	}, "status", "inventory", "entries"))
	require.NoError(t, unstructured.SetNestedField(mi.Object, owner, "spec", "owner"))
	client, _ := fakeClusterClient(mi, cm, claim)

	return captureOutput(t, func() {
		require.NoError(t, executeInstanceDiff(context.Background(), client, nil, "demo", "apps", "uuid-1",
			output.InstanceLogger("demo"), flags))
	})
}

func TestDiff_EmptyRenderListsWhatApplyRemovesByApplyRules(t *testing.T) {
	out := diffOrphans(t, inventory.OwnerCLI, removalFlags{})
	assert.Contains(t, out, "ConfigMap/web (apps) [orphaned - will be removed on next apply]")
	assert.Contains(t, out, "PersistentVolumeClaim/data (apps) [orphaned - kept: pass --delete-data to remove it and its data]")
	assert.Contains(t, out, "--force")

	out = diffOrphans(t, inventory.OwnerCLI, removalFlags{DeleteData: true})
	assert.Contains(t, out, "PersistentVolumeClaim/data (apps) [orphaned - will be removed on next apply]")

	out = diffOrphans(t, inventory.OwnerCLI, removalFlags{NoPrune: true})
	assert.Contains(t, out, "ConfigMap/web (apps) [orphaned - kept: --no-prune removes nothing]")
	assert.NotContains(t, out, "will be removed")

	out = diffOrphans(t, inventory.OwnerController, removalFlags{})
	assert.Contains(t, out, "kept: spec.prune of the instance is not set")
}

// A tracked Namespace that is not rendered is left behind, and a claim the
// diff cannot read again is not said to go.
func TestDiff_ProtectedAndUnreadableOrphans(t *testing.T) {
	ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace",
		"metadata": map[string]any{"name": "extra", "labels": map[string]any{opmlabels.ManagedBy: opmlabels.ManagedByCLI}}}}
	cm := trackedConfigMap("web")
	cm.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI})
	mi := moduleInstanceObj("apps", "demo")
	require.NoError(t, unstructured.SetNestedSlice(mi.Object, []any{
		map[string]any{"kind": "Namespace", "name": "extra", "v": "v1"},
		map[string]any{"kind": "ConfigMap", "namespace": "apps", "name": "web", "v": "v1"},
	}, "status", "inventory", "entries"))
	require.NoError(t, unstructured.SetNestedField(mi.Object, inventory.OwnerCLI, "spec", "owner"))
	client, fake := fakeClusterClient(mi, cm, ns)
	reads := 0
	fake.PrependReactor("get", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
		reads++
		if reads > 1 {
			return true, nil, forbiddenRead("configmaps", "web")
		}
		return false, nil, nil
	})

	out := captureOutput(t, func() {
		require.NoError(t, executeInstanceDiff(context.Background(), client, nil, "demo", "apps", "uuid-1", output.InstanceLogger("demo")))
	})

	assert.Contains(t, out, "Namespace/extra [orphaned - left behind:")
	assert.Contains(t, out, "ConfigMap/web (apps) [orphaned - cannot tell whether the next apply removes it]")
}

// diff does not offer --delete-data for a released claim of a CLI instance.
func TestDiff_ReleasedClaimIsNotOfferedToDeleteData(t *testing.T) {
	claim := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "PersistentVolumeClaim",
		"metadata": map[string]any{"name": "data", "namespace": "apps", "labels": map[string]any{opmlabels.ManagedBy: opmlabels.ManagedByCLI}},
	}}
	mi := moduleInstanceObj("apps", "demo")
	require.NoError(t, unstructured.SetNestedSlice(mi.Object, []any{
		map[string]any{"kind": "PersistentVolumeClaim", "namespace": "apps", "name": "data", "v": "v1"},
	}, "status", "inventory", "entries"))
	require.NoError(t, unstructured.SetNestedField(mi.Object, inventory.OwnerCLI, "spec", "owner"))
	client, _ := fakeClusterClient(mi, claim)

	out := captureOutput(t, func() {
		require.NoError(t, executeInstanceDiff(context.Background(), client, nil, "demo", "apps", "uuid-1",
			output.InstanceLogger("demo")))
	})

	assert.Contains(t, out, "no longer has the instance label")
	assert.NotContains(t, out, "--delete-data")
}
