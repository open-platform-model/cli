package instance

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// delete --delete-data leaves a claim without the instance label, and removes
// the instance's own.
func TestDelete_DeleteDataLeavesAReleasedClaim(t *testing.T) {
	claim := func(name string, labels map[string]string) *unstructured.Unstructured {
		c := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "v1", "kind": "PersistentVolumeClaim",
			"metadata": map[string]any{"name": name, "namespace": "apps"},
		}}
		c.SetLabels(labels)
		return c
	}
	// Both instance labels are gone: the name label alone decides.
	released := claim("old", map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI})
	own := claim("own", map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "uuid-1", opmlabels.ModuleInstanceName: "demo"})
	mi := moduleInstanceObj("apps", "demo")
	require.NoError(t, unstructured.SetNestedField(mi.Object, inventory.OwnerCLI, "spec", "owner"))
	require.NoError(t, unstructured.SetNestedField(mi.Object, "uuid-1", "status", "instanceUUID"))
	require.NoError(t, unstructured.SetNestedSlice(mi.Object, []any{
		map[string]any{"kind": "PersistentVolumeClaim", "namespace": "apps", "name": "old", "v": "v1"},
		map[string]any{"kind": "PersistentVolumeClaim", "namespace": "apps", "name": "own", "v": "v1"},
	}, "status", "inventory", "entries"))
	client, fake := fakeClusterClient(mi, released, own)

	var err error
	out := captureOutput(t, func() {
		err = confirmAndDelete(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
			deleteFlags{SkipConfirm: true, DeleteData: true}, strings.NewReader(""), output.InstanceLogger("demo"))
	})

	require.NoError(t, err)
	var deleted []string
	for _, a := range fake.Actions() {
		if d, ok := a.(k8stesting.DeleteAction); ok && a.GetResource().Resource == "persistentvolumeclaims" {
			deleted = append(deleted, d.GetName())
		}
	}
	assert.Equal(t, []string{"own"}, deleted)
	assert.Contains(t, out, "no longer has the label")
}
