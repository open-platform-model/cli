package platform

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/inventory"
)

func claimObj(name, catalog string, active bool) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "opmodel.dev/v1alpha1", "kind": inventory.KindTransformerRegistration,
		"metadata": map[string]any{"name": name},
		"spec":     map[string]any{"catalog": catalog, "version": "v1.0.0"},
		"status":   map[string]any{"accepted": true, "active": active},
	}}
}

func refusedDoc(observed int64) *ClusterPlatform {
	return &ClusterPlatform{
		Name: "cluster", Generation: 3,
		Spec: map[string]any{"type": "kubernetes", "registry": map[string]any{
			"c.example/new@v1": map[string]any{"version": "2.0.0"},
		}},
		Status: map[string]any{
			"packageIdentity": "gen-2",
			"registry": []any{
				map[string]any{"catalog": "c.example/old@v1", "version": "1.0.0", "enabled": true, "source": EntrySourceSubscription},
				map[string]any{"catalog": "c.example/claimed@v1", "version": "1.0.0", "enabled": true, "source": EntrySourceRegistration},
			},
			"conditions": []any{map[string]any{
				"type": "Ready", "status": "False", "reason": "ComparablePredicates", "message": "two transformers match",
				"observedGeneration": observed,
			}},
		},
	}
}

func claimsClient(listErr error, objs ...runtime.Object) *dynamicfake.FakeDynamicClient {
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{inventory.TransformerRegistrationGVR: "TransformerRegistrationList"}, objs...)
	if listErr != nil {
		dyn.PrependReactor("list", "transformerregistrations", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, listErr
		})
	}
	return dyn
}

// What the Platform asks for is its spec and the active claims, not what the
// controller built last.
func TestAskedPlatform(t *testing.T) {
	dyn := claimsClient(nil, claimObj("a.one", "c.example/claimed@v1", true), claimObj("a.two", "c.example/idle@v1", false))
	doc := refusedDoc(3)

	asked, err := AskedPlatform(context.Background(), dyn, doc)

	require.NoError(t, err)
	assert.True(t, asked.Asked)
	registry := asked.Spec["registry"].(map[string]any)
	assert.Len(t, registry, 2)
	assert.Equal(t, map[string]any{"version": "1.0.0", "enable": true}, registry["c.example/claimed@v1"])
	assert.Contains(t, registry, "c.example/new@v1")
	assert.Len(t, doc.Spec["registry"].(map[string]any), 1, "the document read is not changed")

	denied := apierrors.NewForbidden(inventory.TransformerRegistrationGVR.GroupResource(), "", nil)
	asked, err = AskedPlatform(context.Background(), claimsClient(denied), doc)
	require.NoError(t, err)
	assert.Contains(t, asked.Spec["registry"].(map[string]any), "c.example/claimed@v1")
}

func TestRefusalOf(t *testing.T) {
	refusal := RefusalOf(refusedDoc(3))
	require.NotNil(t, refusal)
	assert.Equal(t, Refusal{Reason: "ComparablePredicates", Message: "two transformers match", Building: "gen-2"}, *refusal)
	assert.Nil(t, RefusalOf(refusedDoc(2)), "a verdict on an earlier spec is not one on this")
	assert.Nil(t, RefusalOf(&ClusterPlatform{}))
}
