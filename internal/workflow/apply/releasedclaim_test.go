package apply

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

// A claim the user took the instance label off, after copying its data, is not
// pruned with --delete-data and leaves the record, while the instance's own
// stale claim goes.
func TestExecute_DeleteDataLeavesAReleasedClaim(t *testing.T) {
	for name, dryRun := range map[string]bool{"apply": false, "dry run": true} {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			logBuf := captureLog(t)
			released, own := releasedDisk(namedClaim), diskClaim("demo-db-scratch")
			// The identity label is gone too: the name label alone decides.
			bare := released.GetLabels()
			delete(bare, opmlabels.ModuleInstanceUUID)
			released.SetLabels(bare)
			// The other claim is of a volume the new version does not have.
			labels := own.GetLabels()
			labels[opmlabels.VolumeName] = "scratch"
			own.SetLabels(labels)
			rec := cliOwnedInstanceWith("demo", "default",
				map[string]any{"kind": "PersistentVolumeClaim", "namespace": "default", "name": namedClaim, "v": "v1"},
				map[string]any{"kind": "PersistentVolumeClaim", "namespace": "default", "name": "demo-db-scratch", "v": "v1"})
			require.NoError(t, unstructured.SetNestedField(rec.Object, "uuid-1", "status", "instanceUUID"))
			cluster := diskCluster(rec, released, own, diskClaim(templateClaim))
			req := diskRequest(cluster, Options{DeleteData: true, DryRun: dryRun}, true)

			require.NoError(t, Execute(context.Background(), req))

			assert.Contains(t, logBuf.String(), "no longer has the label "+opmlabels.ModuleInstanceName)
			if dryRun {
				assert.NotContains(t, cluster.writes(), "delete persistentvolumeclaims demo-db-scratch")
				return
			}
			assert.Contains(t, cluster.writes(), "delete persistentvolumeclaims demo-db-scratch")
			assert.NotContains(t, cluster.writes(), "delete persistentvolumeclaims "+namedClaim)
			entries, written := cluster.writtenInventory(t)
			require.True(t, written)
			assert.NotContains(t, entryNames(entries), namedClaim)
		})
	}
}

// Without --delete-data a released claim is not listed as kept for the flag:
// it leaves the record.
func TestExecute_AReleasedClaimIsNotOfferedToDeleteData(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	rec := cliOwnedInstanceWith("demo", "default",
		map[string]any{"kind": "PersistentVolumeClaim", "namespace": "default", "name": namedClaim, "v": "v1"})
	require.NoError(t, unstructured.SetNestedField(rec.Object, "uuid-1", "status", "instanceUUID"))
	cluster := diskCluster(rec, releasedDisk(namedClaim), diskClaim(templateClaim))

	require.NoError(t, Execute(context.Background(), diskRequest(cluster, Options{}, true)))

	assert.NotContains(t, logBuf.String(), "--delete-data")
	assert.Contains(t, logBuf.String(), "no longer has the label "+opmlabels.ModuleInstanceName)
	entries, written := cluster.writtenInventory(t)
	require.True(t, written)
	assert.NotContains(t, entryNames(entries), namedClaim)
}
