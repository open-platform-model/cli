package apply

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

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

// The CRD schema decides whether the record holds both identities, and a failed
// write is returned, not retried with less.
func TestWriteRecord_TheCRDSchemaDecidesTheIdentities(t *testing.T) {
	for _, hasField := range []bool{true, false} {
		withReleasedCLIVersion(t)
		captureLog(t)
		old := cliOwnedInstance("demo", "default", "keep")
		old.Object["status"].(map[string]any)["instanceUUID"] = "uuid-old"
		cluster := newApplyCluster(old, renderedConfigMap("keep"))
		cluster.dyn.PrependReactor("get", "customresourcedefinitions", func(k8stesting.Action) (bool, runtime.Object, error) {
			crd := makeModuleInstanceCRD(true, true)
			if !hasField {
				require.NoError(t, unstructured.SetNestedSlice(crd.Object, []any{map[string]any{
					"name": "v1alpha1", "served": true, "storage": true,
					"schema": map[string]any{"openAPIV3Schema": map[string]any{"properties": map[string]any{
						"spec":   map[string]any{"properties": map[string]any{"owner": map[string]any{}}},
						"status": map[string]any{"properties": map[string]any{"inventory": map[string]any{}}},
					}}},
				}}, "spec", "versions"))
			}
			return true, crd, nil
		})
		cluster.dyn.PrependReactor("patch", "moduleinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
			if a.GetSubresource() == "status" {
				return true, nil, apierrors.NewServiceUnavailable("down")
			}
			return false, nil, nil
		})

		captureStdout(t, func() {
			require.Error(t, Execute(context.Background(), cluster.request(Options{NoPrune: true}, "new")))
		})

		var writes []map[string]any
		for _, a := range cluster.dyn.Actions() {
			if patch, ok := a.(k8stesting.PatchAction); ok && a.GetSubresource() == "status" {
				var doc map[string]any
				require.NoError(t, json.Unmarshal(patch.GetPatch(), &doc))
				writes = append(writes, doc["status"].(map[string]any))
			}
		}
		require.Len(t, writes, 1, "a failed write is not retried")
		if hasField {
			assert.Equal(t, "uuid-1", writes[0]["instanceUUID"])
			assert.Equal(t, "uuid-old", writes[0]["previousInstanceUUID"])
		} else {
			assert.Equal(t, "uuid-old", writes[0]["instanceUUID"])
			assert.NotContains(t, writes[0], "previousInstanceUUID")
		}
	}
}
