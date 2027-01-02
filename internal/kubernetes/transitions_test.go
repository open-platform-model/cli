package kubernetes

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

func managedEntry(manager, fields string) metav1.ManagedFieldsEntry {
	return metav1.ManagedFieldsEntry{
		Manager: manager, Operation: metav1.ManagedFieldsOperationApply, APIVersion: "v1",
		FieldsType: "FieldsV1", FieldsV1: fieldsV1(fields),
	}
}

// transitionCluster records every patch as "<type> <manager> <body>".
func transitionCluster(live *unstructured.Unstructured) (client *Client, patches *[]string) {
	fake := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), live)
	client = &Client{Dynamic: fake}
	var sent []string
	fake.PrependReactor("patch", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		patch := action.(k8stesting.PatchActionImpl)
		sent = append(sent, string(patch.GetPatchType())+" "+patch.PatchOptions.FieldManager+" "+string(patch.GetPatch()))
		return true, live.DeepCopy(), nil
	})
	return client, &sent
}

func secretResources(client *Client, live *unstructured.Unstructured) func() (bool, []string, error) {
	rendered := secret(map[string]any{"new": "bg=="})
	return func() (bool, []string, error) {
		resources := client.ResourceClient(liveGVR(live), "apps")
		_, changed, notes, err := beforeApply(context.Background(), resources, rendered, live, false)
		return changed, notes, err
	}
}

// The keys a module dropped from a Secret written through stringData are
// removed before the apply, and a dry run only says so.
func TestBeforeApply_RemovesTheDroppedSecretKeys(t *testing.T) {
	live := secret(map[string]any{"new": "bg==", "password": "b2xk"})
	live.SetResourceVersion("7")
	live.SetManagedFields([]metav1.ManagedFieldsEntry{managedEntry("opm-cli", `{"f:stringData":{"f:new":{},"f:password":{}}}`)})
	client, sent := transitionCluster(live)

	changed, notes, err := secretResources(client, live)()

	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, []string{"removes key password"}, notes)
	require.Len(t, *sent, 1)
	assert.Equal(t, string(types.MergePatchType)+` opm-cli {"data":{"password":null},"metadata":{"resourceVersion":"7"}}`, (*sent)[0])

	_, _, notes, err = beforeApply(context.Background(), client.ResourceClient(liveGVR(live), "apps"), secret(map[string]any{"new": "bg=="}), live, true)
	require.NoError(t, err)
	assert.Equal(t, []string{"would remove key password"}, notes)
	assert.Len(t, *sent, 1, "a dry run changes nothing")
}

// A key that the Secret names as unmanaged stays, and no line says otherwise.
func TestBeforeApply_KeepsANamedSecretKey(t *testing.T) {
	live := secret(map[string]any{"new": "bg==", "password": "b2xk"})
	live.SetAnnotations(map[string]string{opmlabels.AnnotationUnmanagedFields: ".data.password"})
	live.SetManagedFields([]metav1.ManagedFieldsEntry{managedEntry("opm-cli", `{"f:stringData":{"f:new":{},"f:password":{}}}`)})
	client, sent := transitionCluster(live)

	for _, dryRun := range []bool{true, false} {
		_, changed, notes, err := beforeApply(context.Background(), client.ResourceClient(liveGVR(live), "apps"), secret(map[string]any{"new": "bg=="}), live, dryRun)

		require.NoError(t, err)
		assert.False(t, changed)
		assert.Empty(t, notes)
		assert.Empty(t, *sent)
	}
}

// After the controller applied an object and it came back, both hold its
// fields; they are joined under the CLI so that a later apply can remove one.
func TestTakeOverControllerFields(t *testing.T) {
	live := clusterObject("v1", "ConfigMap", "apps", "c")
	live.SetManagedFields([]metav1.ManagedFieldsEntry{
		managedEntry("opm-cli", `{"f:data":{"f:a":{}}}`),
		managedEntry("opm-controller", `{"f:data":{"f:a":{},"f:b":{}}}`),
		managedEntry("kubectl", `{"f:data":{"f:c":{}}}`),
	})

	merged, ok := takeOverControllerFields(live)

	require.True(t, ok)
	require.Len(t, merged, 2)
	assert.Equal(t, "opm-cli", merged[0].Manager)
	var fields map[string]any
	raw, err := json.Marshal(merged[0].FieldsV1)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &fields))
	assert.Equal(t, map[string]any{"f:data": map[string]any{"f:a": map[string]any{}, "f:b": map[string]any{}}}, fields)
	assert.Equal(t, "kubectl", merged[1].Manager, "another writer keeps its fields")

	live.SetManagedFields([]metav1.ManagedFieldsEntry{managedEntry("opm-controller", `{"f:data":{"f:a":{}}}`)})
	merged, ok = takeOverControllerFields(live)
	require.True(t, ok)
	assert.Equal(t, "opm-cli", merged[0].Manager)

	live.SetManagedFields([]metav1.ManagedFieldsEntry{managedEntry("opm-cli", `{"f:data":{"f:a":{}}}`)})
	_, ok = takeOverControllerFields(live)
	assert.False(t, ok)
}

// A workload that stops rendering replicas keeps its count through a hand-over
// apply without force.
func TestBeforeApply_HandsTheReplicaCountOver(t *testing.T) {
	live := clusterObject("apps/v1", "Deployment", "apps", "web")
	live.Object["spec"] = map[string]any{"replicas": int64(5)}
	live.SetManagedFields([]metav1.ManagedFieldsEntry{managedEntry("opm-cli", `{"f:spec":{"f:replicas":{}}}`)})
	client, sent := transitionCluster(live)
	rendered := clusterObject("apps/v1", "Deployment", "apps", "web")
	rendered.Object["spec"] = map[string]any{}

	_, changed, _, err := beforeApply(context.Background(), client.ResourceClient(liveGVR(live), "apps"), rendered, live, false)

	require.NoError(t, err)
	assert.True(t, changed)
	require.Len(t, *sent, 1)
	assert.Contains(t, (*sent)[0], string(types.ApplyPatchType)+" opm-replicas-handover ")
	assert.Contains(t, (*sent)[0], `"replicas":5`)

	applied := rendered.DeepCopy()
	applyTransitions(applied, live, rendered)
	replicas, _, _ := unstructured.NestedInt64(applied.Object, "spec", "replicas")
	assert.EqualValues(t, 5, replicas, "the diff keeps the count")
}

func liveGVR(obj *unstructured.Unstructured) schema.GroupVersionResource {
	gvr, _ := meta.UnsafeGuessKindToResource(obj.GroupVersionKind())
	return gvr
}

func fieldsV1(raw string) *metav1.FieldsV1 {
	out := &metav1.FieldsV1{}
	if err := json.Unmarshal([]byte(raw), out); err != nil {
		panic(err)
	}
	return out
}

// After a hand-back the dry run of the apply still holds what only the
// take-over lets the apply remove: the diff names it and drops it.
func TestDiff_NamesWhatATakeOverRemoves(t *testing.T) {
	live := clusterObject("v1", "ConfigMap", "apps", "c")
	live.Object["data"] = map[string]any{"a": "1", "b": "2", "c": "3"}
	live.SetManagedFields([]metav1.ManagedFieldsEntry{
		managedEntry("opm-controller", `{"f:data":{"f:a":{},"f:b":{},"f:c":{}}}`),
		managedEntry("kubectl", `{"f:data":{"f:c":{}}}`),
	})
	rendered := clusterObject("v1", "ConfigMap", "apps", "c")
	rendered.Object["data"] = map[string]any{"a": "1"}
	client, _ := dryRunCluster(t, func(string, *unstructured.Unstructured) (*unstructured.Unstructured, error) {
		return live.DeepCopy(), nil
	}, live)

	result, err := Diff(context.Background(), client, []*unstructured.Unstructured{rendered}, "i", NewComparer(), DiffOptions{FieldManager: "opm-cli"})

	require.NoError(t, err)
	require.Equal(t, 1, result.Modified)
	assert.Equal(t, []string{"would remove data.b, which the controller applied"}, result.Resources[0].Notes)
	assert.Contains(t, result.Resources[0].Diff, "b")

	_, _, notes, err := beforeApply(context.Background(), client.ResourceClient(liveGVR(live), "apps"), rendered, live, true)
	require.NoError(t, err)
	assert.Equal(t, []string{"would remove data.b, which the controller applied"}, notes)
}

func TestTakenOverRemovals_ListItems(t *testing.T) {
	live := clusterObject("apps/v1", "Deployment", "apps", "web")
	live.SetManagedFields([]metav1.ManagedFieldsEntry{managedEntry("opm-controller",
		`{"f:spec":{"f:containers":{"k:{\"name\":\"a\"}":{".":{},"f:image":{},"f:args":{}},"k:{\"name\":\"b\"}":{".":{}}}}}`)})
	rendered := clusterObject("apps/v1", "Deployment", "apps", "web")
	rendered.Object["spec"] = map[string]any{"containers": []any{map[string]any{"name": "a", "image": "i"}}}
	applied := clusterObject("apps/v1", "Deployment", "apps", "web")
	applied.Object["spec"] = map[string]any{"containers": []any{
		map[string]any{"name": "a", "image": "i", "args": []any{"x"}}, map[string]any{"name": "b"},
	}}

	removed := takenOverRemovals(live, rendered, applied)

	assert.Equal(t, []string{`spec.containers[{"name":"a"}].args`, `spec.containers[{"name":"b"}]`}, removed)
	assert.Equal(t, rendered.Object["spec"], applied.Object["spec"])
}
