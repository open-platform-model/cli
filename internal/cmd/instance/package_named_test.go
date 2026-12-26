package instance

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/workflow/query"
)

// An app that Flux installs is found and named as a ModulePackage, by the
// instance label of its objects, and the list says that it is not in it.
func TestModulePackageAppIsNamed(t *testing.T) {
	pkg := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": inventory.APIVersionModuleInstance, "kind": "ModulePackage",
		"metadata": map[string]any{"name": "shop-pkg", "namespace": "apps"},
		"status": map[string]any{"instanceUUID": "uuid-9", "inventory": map[string]any{"entries": []any{
			map[string]any{"kind": "ConfigMap", "namespace": "apps", "name": "web", "v": "v1"},
		}}},
	}}
	cm := trackedConfigMap("web")
	cm.SetLabels(map[string]string{opmlabels.ModuleInstanceName: "shop"})

	for name, selector := range map[string]*cmdutil.InstanceSelectorFlags{
		"by name": {InstanceName: "shop"}, "by identity": {InstanceID: "uuid-9"},
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := fakeClusterClient(pkg.DeepCopy(), cm.DeepCopy())
			var err error
			out := captureOutput(t, func() {
				_, _, _, _, err = query.ResolveInventory(context.Background(), client, selector, "apps", output.InstanceLogger("shop"))
			})

			requireExitCode(t, err, opmexit.ExitNotFound)
			assert.Contains(t, out, "installed by ModulePackage apps/shop-pkg")
		})
	}

	t.Run("another name", func(t *testing.T) {
		client, _ := fakeClusterClient(pkg.DeepCopy(), cm.DeepCopy())
		out := captureOutput(t, func() {
			_, _, _, _, _ = query.ResolveInventory(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "other"}, "apps", output.InstanceLogger("other"))
		})
		assert.NotContains(t, out, "ModulePackage")
	})

	t.Run("list", func(t *testing.T) {
		client, _ := fakeClusterClient(pkg.DeepCopy())
		out := captureOutput(t, func() {
			require.NoError(t, showInstanceList(context.Background(), client, nil, output.FormatTable, "apps", false))
		})
		assert.Contains(t, out, "apps/shop-pkg")

		out = captureOutput(t, func() {
			require.NoError(t, showInstanceList(context.Background(), client, nil, output.FormatJSON, "apps", false))
		})
		assert.NotContains(t, out, "shop-pkg")
	})
}
