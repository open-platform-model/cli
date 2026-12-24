package instance

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

const contract = "a.example/contracts/backup@v1"

// providerClaim is the registration of the instance apps/demo, accepted and
// held by the controller's finalizer.
func providerClaim() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": inventory.APIVersionModuleInstance, "kind": inventory.KindTransformerRegistration,
		"metadata": map[string]any{"name": "apps.demo", "finalizers": []any{inventory.ClaimFinalizer}},
		"spec": map[string]any{
			"provides":    []any{contract},
			"providerRef": map[string]any{"name": "demo", "namespace": "apps"},
		},
		"status": map[string]any{"active": true},
	}}
}

func consumer() *unstructured.Unstructured {
	mi := moduleInstanceObj("other", "shop")
	mi.Object["status"] = map[string]any{"requiredContracts": []any{contract}}
	return mi
}

// providerDelete runs the delete of apps/demo, a provider whose software is
// one ConfigMap.
func providerDelete(t *testing.T, owner string, flags deleteFlags, prepare func(*kubernetes.Client), objs ...runtime.Object) (out string, writes []string, err error) {
	t.Helper()
	mi := moduleInstanceObj("apps", "demo")
	require.NoError(t, unstructured.SetNestedField(mi.Object, owner, "spec", "owner"))
	require.NoError(t, unstructured.SetNestedSlice(mi.Object, []any{
		map[string]any{"kind": "ConfigMap", "namespace": "apps", "name": "software", "v": "v1"},
	}, "status", "inventory", "entries"))
	cm := trackedConfigMap("software")
	cm.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI})
	client, fake := fakeClusterClient(append([]runtime.Object{mi, cm}, objs...)...)
	if prepare != nil {
		prepare(client)
	}

	inv, err := inventory.GetRecord(context.Background(), client, "demo", "apps")
	require.NoError(t, err)
	flags.SkipConfirm = true
	out = captureOutput(t, func() {
		err = deleteResolvedInstance(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
			inv, []*unstructured.Unstructured{cm}, nil, func(controllerClaims) bool { return true }, flags, output.InstanceLogger("demo"))
	})
	for _, a := range fake.Actions() {
		switch a.GetVerb() {
		case "delete", "patch":
			writes = append(writes, a.GetVerb()+" "+a.GetResource().Resource)
		}
	}
	return out, writes, err
}

func TestDeleteProviderInUseIsRefusedBeforeAnyWrite(t *testing.T) {
	for _, owner := range []string{inventory.OwnerCLI, inventory.OwnerController} {
		for _, dryRun := range []bool{false, true} {
			prune := func(c *kubernetes.Client) {
				mi, err := c.ResourceClient(inventory.ModuleInstanceGVR, "apps").Get(context.Background(), "demo", metav1.GetOptions{})
				require.NoError(t, err)
				require.NoError(t, unstructured.SetNestedField(mi.Object, true, "spec", "prune"))
				_, err = c.ResourceClient(inventory.ModuleInstanceGVR, "apps").Update(context.Background(), mi, metav1.UpdateOptions{})
				require.NoError(t, err)
			}
			_, writes, err := providerDelete(t, owner, deleteFlags{DryRun: dryRun}, prune, providerClaim(), consumer())

			requireExitCode(t, err, opmexit.ExitValidationError)
			assert.Contains(t, err.Error(), "other/shop", owner)
			assert.Contains(t, err.Error(), "--force-provider", owner)
			assert.Empty(t, writes, owner)
		}
	}
}

func TestDeleteProviderForced_CLIOwnedRemovesTheClaimToo(t *testing.T) {
	var client *kubernetes.Client
	out, writes, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{ForceProvider: true},
		func(c *kubernetes.Client) { client = c }, providerClaim(), consumer())

	require.NoError(t, err, out)
	assert.Contains(t, writes, "delete transformerregistrations")
	assert.Contains(t, writes, "patch transformerregistrations", "the finalizer is removed")
	assert.Contains(t, writes, "delete configmaps")
	assert.Contains(t, out, "other/shop")
	_, err = client.ResourceClient(inventory.TransformerRegistrationGVR, "").Get(context.Background(), "apps.demo", metav1.GetOptions{})
	assert.True(t, apierrors.IsNotFound(err), "the provider can be installed again")
}

func TestDeleteProviderUnused_CLIOwnedRemovesTheLeftoverClaim(t *testing.T) {
	out, writes, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{}, nil, providerClaim())

	require.NoError(t, err, out)
	assert.Contains(t, writes, "delete transformerregistrations")
}

func TestDeleteProvider_AClaimTheUserMayNotDeleteIsNamed(t *testing.T) {
	_, _, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{ForceProvider: true}, nil, providerClaim())
	require.NoError(t, err)

	mi := moduleInstanceObj("apps", "demo")
	require.NoError(t, unstructured.SetNestedField(mi.Object, inventory.OwnerCLI, "spec", "owner"))
	client, fake := fakeClusterClient(mi, providerClaim())
	fake.PrependReactor("delete", "transformerregistrations", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "transformerregistrations"}, "apps.demo", errors.New("no"))
	})
	inv, err := inventory.GetRecord(context.Background(), client, "demo", "apps")
	require.NoError(t, err)
	out := captureOutput(t, func() {
		require.NoError(t, deleteResolvedInstance(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
			inv, nil, nil, func(controllerClaims) bool { return true }, deleteFlags{SkipConfirm: true}, output.InstanceLogger("demo")))
	})

	assert.Contains(t, out, "TransformerRegistration stays")
	assert.Contains(t, out, "kubectl delete transformerregistration apps.demo")
}

func TestDeleteProvider_IncompleteCheckIsSaidAndRefusesOnlyOnWhatIsKnown(t *testing.T) {
	out, _, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{}, func(c *kubernetes.Client) {}, providerClaim())
	require.NoError(t, err, out)

	mi := moduleInstanceObj("apps", "demo")
	require.NoError(t, unstructured.SetNestedField(mi.Object, inventory.OwnerCLI, "spec", "owner"))
	client, fake := fakeClusterClient(mi, providerClaim(), consumer())
	fake.PrependReactor("list", "moduleinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() == "" {
			return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "moduleinstances"}, "", errors.New("no"))
		}
		return false, nil, nil
	})
	inv, err := inventory.GetRecord(context.Background(), client, "demo", "apps")
	require.NoError(t, err)
	out = captureOutput(t, func() {
		require.NoError(t, deleteResolvedInstance(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
			inv, nil, nil, func(controllerClaims) bool { return true }, deleteFlags{SkipConfirm: true}, output.InstanceLogger("demo")))
	})

	assert.Contains(t, out, `only namespace "apps" was checked`)
	for _, a := range fake.Actions() {
		assert.NotEqual(t, "patch", a.GetVerb(), "the finalizer stays: the check was not complete")
	}
}

func TestDeleteFlagForceProvider(t *testing.T) {
	cmd := NewInstanceDeleteCmd(nil)
	require.NotNil(t, cmd.Flags().Lookup("force-provider"))
	assert.Contains(t, cmd.Long, "opmodel.dev/force-provider-delete")
}

// The controller learns of the flag through the annotation, set before the
// delete.
func TestSetForceProviderDelete(t *testing.T) {
	mi := moduleInstanceObj("apps", "demo")
	client, _ := fakeClusterClient(mi)

	require.NoError(t, setForceProviderDelete(context.Background(), client, &inventory.Record{Name: "demo", Namespace: "apps"}))

	got, err := client.ResourceClient(inventory.ModuleInstanceGVR, "apps").Get(context.Background(), "demo", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, "true", got.GetAnnotations()["opmodel.dev/force-provider-delete"])
}
