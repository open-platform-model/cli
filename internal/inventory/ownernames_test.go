package inventory

import (
	"context"
	"testing"

	"github.com/open-platform-model/cli/internal/kubernetes"
	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const (
	otherUUID = "86d3c4ad-1e90-526a-b6ff-48549872b1cd"
	ownUUID   = "833d960e-1e90-526a-b6ff-48549872b1cd"
)

// ownerRecord is the ModuleInstance of the instance that holds an object.
func ownerRecord(name, namespace, uuid string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": GroupOpmodel + "/" + VersionV1Alpha1,
		"kind":       "ModuleInstance",
		"metadata":   map[string]any{"name": name, "namespace": namespace},
		"status":     map[string]any{"instanceUUID": uuid},
	}}
}

// A refusal about an object of another instance names that instance by
// namespace and name. The UUID the user has to set stays a UUID.
func TestGuard_NamesTheOtherInstance(t *testing.T) {
	object := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "ConfigMap",
		"metadata": map[string]any{
			"name": "cfg", "namespace": "apps",
			"labels": map[string]any{
				"app.kubernetes.io/managed-by":     "opm-cli",
				"module-instance.opmodel.dev/uuid": otherUUID,
			},
		},
	}}
	in := GuardInput{Entries: []k8sinventory.Entry{entry("", "ConfigMap", "apps", "cfg")}, InstanceUUID: ownUUID}

	guard := func(client *kubernetes.Client) error {
		result, err := Guard(context.Background(), client, in)
		NewOwnerNamer(client, "apps").Guard(context.Background(), &result, err)
		return err
	}

	err := guard(newDynamicClient(object, ownerRecord("m1", "other", otherUUID)))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "belongs to instance other/m1")
	assert.Contains(t, err.Error(), "remove it from instance other/m1")
	assert.Contains(t, err.Error(), "opmodel.dev/adopt="+ownUUID)
	assert.NotContains(t, err.Error(), otherUUID)

	err = guard(newDynamicClient(object))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "belongs to module instance "+otherUUID, "with no record the UUID is all there is")
}
