package apply

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// A record that holds two identities deletes and prunes the objects of both,
// and still leaves another instance's object alone.
func TestDeleteRecorded_AcceptsBothIdentities(t *testing.T) {
	captureLog(t)
	object := func(name, uuid string) *unstructured.Unstructured {
		cm := renderedConfigMap(name)
		cm.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: uuid})
		return cm
	}
	live := []*unstructured.Unstructured{object("old", "uuid-old"), object("new", "uuid-new"), object("theirs", "uuid-other")}
	record := cliOwnedInstance("demo", "default", "old", "new", "theirs")
	status := record.Object["status"].(map[string]any)
	status["instanceUUID"], status["previousInstanceUUID"] = "uuid-new", "uuid-old"
	cluster := newApplyCluster(append([]*unstructured.Unstructured{record}, live...)...)
	rec, err := inventory.GetRecord(context.Background(), cluster.client, "demo", "default")
	require.NoError(t, err)

	_, err = DeleteRecorded(context.Background(), DeleteRequest{
		Client: cluster.client, InstanceName: "demo", Namespace: "default",
		Record: rec, Live: live, Log: output.InstanceLogger("demo"),
	})

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"configmaps/old", "configmaps/new", "moduleinstances/demo"}, cluster.deletes())
}
