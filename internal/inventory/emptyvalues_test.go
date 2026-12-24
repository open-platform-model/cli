package inventory

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// specPatches applies a spec with values against a server that answers each
// apply with echo, and returns the values of each document sent.
func specPatches(t *testing.T, values, echo map[string]any) []any {
	t.Helper()
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	var sent []any
	dyn.PrependReactor("patch", "moduleinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		var doc map[string]any
		require.NoError(t, json.Unmarshal(a.(k8stesting.PatchAction).GetPatch(), &doc))
		spec := doc["spec"].(map[string]any)
		v, ok := spec["values"]
		if !ok {
			v = "absent"
		}
		sent = append(sent, v)
		return true, &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"values": echo}}}, nil
	})
	_, err := ApplySpec(context.Background(), &kubernetes.Client{Dynamic: dyn}, SpecInput{Name: "x", Namespace: "default", Values: values})
	require.NoError(t, err)
	return sent
}

// Server-side apply of {} over earlier values reaches the API server as null,
// which the CRD refuses: no values are written instead.
func TestApplySpec_EmptyValuesAreLeftOut(t *testing.T) {
	assert.Equal(t, []any{"absent"}, specPatches(t, map[string]any{}, nil))
}

// An empty map nested in the values is stored as null by the first apply over
// earlier keys; the same document applied again restores it.
func TestApplySpec_NestedEmptyMapIsAppliedAgain(t *testing.T) {
	values := map[string]any{"web": map[string]any{}}
	assert.Len(t, specPatches(t, values, map[string]any{"web": nil}), 2)
	assert.Len(t, specPatches(t, values, map[string]any{"web": map[string]any{}}), 1, "stored as sent")
	assert.Len(t, specPatches(t, map[string]any{"a": "b"}, map[string]any{"a": "b"}), 1)
}
