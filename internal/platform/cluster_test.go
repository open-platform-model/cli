package platform

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8sschema "k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
)

// newFakeDynamic builds a fake dynamic client that knows the Platform GVR,
// pre-seeded with objs.
func newFakeDynamic(objs ...runtime.Object) *dynamicfake.FakeDynamicClient {
	scheme := runtime.NewScheme()
	gvrToKind := map[k8sschema.GroupVersionResource]string{
		inventory.PlatformGVR: inventory.KindPlatform + "List",
	}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, gvrToKind, objs...)
}

func clusterPlatformObj(spec map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": inventory.GroupOpmodel + "/" + inventory.VersionV1Alpha1,
		"kind":       inventory.KindPlatform,
		"metadata":   map[string]any{"name": inventory.PlatformSingletonName},
		"spec":       spec,
	}}
}

// clusterPlatformObjWithStatus is the reconciled document: a generation on
// metadata and the controller's recorded status beside the spec.
func clusterPlatformObjWithStatus(spec, status map[string]any, generation int64) *unstructured.Unstructured {
	obj := clusterPlatformObj(spec)
	obj.Object["metadata"] = map[string]any{
		"name":       inventory.PlatformSingletonName,
		"generation": generation,
	}
	obj.Object["status"] = status
	return obj
}

func TestClusterPlatformGetterFor_ReadsSpecAndStatus(t *testing.T) {
	dyn := newFakeDynamic(clusterPlatformObjWithStatus(
		map[string]any{"type": "kubernetes"},
		map[string]any{
			"observedGeneration": int64(7),
			"packageIdentity":    "gen-7-3f9a1c2b",
			"controllerVersion":  "v1.0.0-alpha.20",
			"registry": []any{
				map[string]any{
					"catalog": "opmodel.dev/catalogs/opm@v4",
					"version": "4.4.0",
					"enabled": true,
					"source":  EntrySourceSubscription,
				},
			},
		}, 7))

	doc, unavailable, err := ClusterPlatformGetterFor(dyn)(context.Background())
	require.NoError(t, err)
	assert.Empty(t, unavailable)
	require.NotNil(t, doc)
	assert.Equal(t, inventory.PlatformSingletonName, doc.Name)
	assert.Equal(t, int64(7), doc.Generation)
	assert.Equal(t, "kubernetes", doc.Spec["type"])
	require.NotNil(t, doc.Status, "the getter returns the status half undecoded")
	assert.Equal(t, "gen-7-3f9a1c2b", doc.Status["packageIdentity"])
}

// A Platform no controller has reconciled carries no status: the solo-cluster
// case, which resolution answers by generating from the spec.
func TestClusterPlatformGetterFor_NoStatusIsNotAnError(t *testing.T) {
	dyn := newFakeDynamic(clusterPlatformObj(map[string]any{"type": "kubernetes"}))

	doc, unavailable, err := ClusterPlatformGetterFor(dyn)(context.Background())
	require.NoError(t, err)
	assert.Empty(t, unavailable)
	require.NotNil(t, doc)
	assert.Nil(t, doc.Status)
}

func TestClusterPlatformGetterFor_NotFoundIsFallback(t *testing.T) {
	dyn := newFakeDynamic()

	doc, unavailable, err := ClusterPlatformGetterFor(dyn)(context.Background())
	require.NoError(t, err)
	assert.Nil(t, doc)
	assert.Contains(t, unavailable, "no Platform CR")
}

func TestClusterPlatformGetterFor_ForbiddenIsFallback(t *testing.T) {
	dyn := newFakeDynamic()
	dyn.PrependReactor("get", "platforms", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(
			k8sschema.GroupResource{Group: inventory.GroupOpmodel, Resource: inventory.ResourcePlatforms},
			inventory.PlatformSingletonName, nil)
	})

	doc, unavailable, err := ClusterPlatformGetterFor(dyn)(context.Background())
	require.NoError(t, err)
	assert.Nil(t, doc)
	assert.Contains(t, unavailable, "RBAC")
}

func TestEnsureClusterPlatform_CreatesWhenAbsent(t *testing.T) {
	dyn := newFakeDynamic()

	require.NoError(t, EnsureClusterPlatform(context.Background(), dyn, Seed{Entries: []Entry{
		{Path: DefaultCatalogPath, Version: "2.0.0-alpha.3", Enable: true},
		{Path: config.Catalog5Path, Version: "5.0.0", Enable: true},
	}}))

	created, err := dyn.Resource(inventory.PlatformGVR).Get(context.Background(),
		inventory.PlatformSingletonName, metav1.GetOptions{})
	require.NoError(t, err)

	assert.Equal(t, inventory.PlatformSingletonName, created.GetName())
	assert.Equal(t, inventory.KindPlatform, created.GetKind())

	typ, _, err := unstructured.NestedString(created.Object, "spec", "type")
	require.NoError(t, err)
	assert.Equal(t, "kubernetes", typ)

	version, _, err := unstructured.NestedString(created.Object,
		"spec", "registry", DefaultCatalogPath, "version")
	require.NoError(t, err)
	assert.Equal(t, "2.0.0-alpha.3", version, "the resolved version is what gets pinned")
	version5, _, err := unstructured.NestedString(created.Object,
		"spec", "registry", config.Catalog5Path, "version")
	require.NoError(t, err)
	assert.Equal(t, "5.0.0", version5, "catalog 5 is seeded beside catalog 4")

	// The wire spec keeps the name in metadata only.
	spec, _, err := unstructured.NestedMap(created.Object, "spec")
	require.NoError(t, err)
	_, hasName := spec["name"]
	assert.False(t, hasName, "spec must not carry a name field")
}

func TestEnsureClusterPlatform_ExistingPlatformIsUntouched(t *testing.T) {
	existing := clusterPlatformObj(map[string]any{
		"type": "kubernetes",
		"registry": map[string]any{
			DefaultCatalogPath: map[string]any{"version": "2.0.0-alpha.1"},
		},
	})
	dyn := newFakeDynamic(existing)

	require.NoError(t, EnsureClusterPlatform(context.Background(), dyn, oneEntry("2.0.0-alpha.3")))

	after, err := dyn.Resource(inventory.PlatformGVR).Get(context.Background(),
		inventory.PlatformSingletonName, metav1.GetOptions{})
	require.NoError(t, err)
	version, _, err := unstructured.NestedString(after.Object,
		"spec", "registry", DefaultCatalogPath, "version")
	require.NoError(t, err)
	assert.Equal(t, "2.0.0-alpha.1", version,
		"install must never rewrite the catalog pin of an existing Platform")
}

func TestEnsureClusterPlatform_ForbiddenDegradesToWarning(t *testing.T) {
	dyn := newFakeDynamic()
	dyn.PrependReactor("create", "platforms", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(
			k8sschema.GroupResource{Group: inventory.GroupOpmodel, Resource: inventory.ResourcePlatforms},
			inventory.PlatformSingletonName, nil)
	})

	assert.NoError(t, EnsureClusterPlatform(context.Background(), dyn, oneEntry("2.0.0-alpha.3")),
		"an RBAC-denied create must not fail an otherwise successful install")
}

func TestEnsureClusterPlatform_UnexpectedErrorPropagates(t *testing.T) {
	dyn := newFakeDynamic()
	dyn.PrependReactor("create", "platforms", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewInternalError(assert.AnError)
	})

	err := EnsureClusterPlatform(context.Background(), dyn, oneEntry("2.0.0-alpha.3"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "creating cluster Platform")
}

// oneEntry is a seed of catalog 4 alone.
func oneEntry(version string) Seed {
	return Seed{Entries: []Entry{{Path: DefaultCatalogPath, Version: version, Enable: true}}}
}
