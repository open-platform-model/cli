package instance

import (
	"context"
	"testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// movedInstance is a CLI-owned record of apps/demo that keeps the identity
// "uuid-old" beside "uuid-1" and tracks the ConfigMap web.
func movedInstance(t *testing.T) *unstructured.Unstructured {
	t.Helper()
	mi := moduleInstanceObj("apps", "demo")
	mi.Object["spec"] = map[string]any{"owner": inventory.OwnerCLI}
	mi.Object["status"] = map[string]any{
		"instanceUUID": "uuid-1", "previousInstanceUUID": "uuid-old",
		"inventory": map[string]any{"revision": int64(2), "entries": []any{
			map[string]any{"kind": "ConfigMap", "namespace": "apps", "name": "web", "v": "v1"},
		}},
	}
	return mi
}

// The diff judges an orphan as the prune does: with both identities of the
// instance, and with no other.
func TestDiff_AcceptsBothIdentitiesOfTheInstance(t *testing.T) {
	for uuid, want := range map[string]string{
		"uuid-old":   "ConfigMap/web (apps) [orphaned - will be removed on next apply]",
		"uuid-1":     "ConfigMap/web (apps) [orphaned - will be removed on next apply]",
		"uuid-other": "ConfigMap/web (apps) [orphaned - left behind:",
	} {
		cm := trackedConfigMap("web")
		cm.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: uuid})
		client, _ := fakeClusterClient(movedInstance(t), cm)
		out := captureOutput(t, func() {
			require.NoError(t, executeInstanceDiff(context.Background(), client, nil, "demo", "apps", "uuid-1", output.InstanceLogger("demo")))
		})
		assert.Contains(t, out, want, uuid)
	}
}

// A registration that still carries the earlier identity is the instance's
// and is removed; one of another instance stays.
func TestDeleteProvider_AClaimOfTheEarlierIdentityIsRemoved(t *testing.T) {
	for uuid, removed := range map[string]bool{"uuid-old": true, "uuid-1": true, "uuid-other": false} {
		claim := providerClaim()
		claim.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByController, opmlabels.ModuleInstanceUUID: uuid})
		client, fake := fakeClusterClient([]runtime.Object{movedInstance(t), claim}...)
		inv, err := inventory.GetRecord(context.Background(), client, "demo", "apps")
		require.NoError(t, err)

		captureOutput(t, func() {
			require.NoError(t, deleteResolvedInstance(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
				inv, nil, nil, func(*controllerClaims) bool { return true }, deleteFlags{SkipConfirm: true}, output.InstanceLogger("demo")))
		})

		deleted := false
		for _, a := range fake.Actions() {
			deleted = deleted || a.GetVerb() == "delete" && a.GetResource().Resource == "transformerregistrations"
		}
		assert.Equal(t, removed, deleted, uuid)
	}
}
