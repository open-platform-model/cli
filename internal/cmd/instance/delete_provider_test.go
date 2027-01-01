package instance

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	fakedynamic "k8s.io/client-go/dynamic/fake"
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
		"metadata": map[string]any{"name": "apps.demo", "finalizers": []any{inventory.ClaimFinalizer},
			"labels": map[string]any{opmlabels.ManagedBy: opmlabels.ManagedByController}},
		"spec": map[string]any{
			"provides":    []any{contract},
			"providerRef": map[string]any{"name": "demo", "namespace": "apps"},
		},
		"status": map[string]any{"accepted": true, "active": true},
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
	if owner == inventory.OwnerController {
		mi.SetFinalizers([]string{inventory.CleanupFinalizer})
	}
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
			inv, []*unstructured.Unstructured{cm}, nil, func(*controllerClaims) bool { return true }, flags, output.InstanceLogger("demo"))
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

// An instance the CLI applied without the provider does not use it. One the
// controller applies skips nothing, whatever annotation it still carries.
func TestDeleteProvider_ASkippedContractIsNoUse(t *testing.T) {
	skipper := func(owner string) *unstructured.Unstructured {
		mi := consumer()
		require.NoError(t, unstructured.SetNestedField(mi.Object, owner, "spec", "owner"))
		mi.SetAnnotations(map[string]string{inventory.AnnotationSkippedContracts: "data=" + contract})
		return mi
	}

	_, _, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{DryRun: true}, nil, providerClaim(), skipper(inventory.OwnerCLI))
	assert.NoError(t, err)

	_, _, err = providerDelete(t, inventory.OwnerCLI, deleteFlags{DryRun: true}, nil, providerClaim(), skipper(inventory.OwnerController))
	requireExitCode(t, err, opmexit.ExitValidationError)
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
			inv, nil, nil, func(*controllerClaims) bool { return true }, deleteFlags{SkipConfirm: true}, output.InstanceLogger("demo")))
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
			inv, nil, nil, func(*controllerClaims) bool { return true }, deleteFlags{SkipConfirm: true}, output.InstanceLogger("demo")))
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

func TestDeleteProvider_OtherClaimsAndTheOwnDemandDoNotRefuse(t *testing.T) {
	elsewhere := providerClaim()
	require.NoError(t, unstructured.SetNestedField(elsewhere.Object, "someone", "spec", "providerRef", "name"))
	_, writes, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{}, nil, elsewhere, consumer())
	require.NoError(t, err, "the claim names another provider")
	assert.NotContains(t, writes, "delete transformerregistrations")

	// The instance requires what it provides itself.
	own := func(c *kubernetes.Client) {
		mi, err := c.ResourceClient(inventory.ModuleInstanceGVR, "apps").Get(context.Background(), "demo", metav1.GetOptions{})
		require.NoError(t, err)
		require.NoError(t, unstructured.SetNestedStringSlice(mi.Object, []string{contract}, "status", "requiredContracts"))
		_, err = c.ResourceClient(inventory.ModuleInstanceGVR, "apps").Update(context.Background(), mi, metav1.UpdateOptions{})
		require.NoError(t, err)
	}
	_, _, err = providerDelete(t, inventory.OwnerCLI, deleteFlags{}, own, providerClaim())
	require.NoError(t, err)
}

func TestDeleteProvider_AClaimOfAnotherOwnerStays(t *testing.T) {
	claim := providerClaim()
	claim.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByController, opmlabels.ModuleInstanceUUID: "uuid-other"})
	mi := moduleInstanceObj("apps", "demo")
	require.NoError(t, unstructured.SetNestedField(mi.Object, inventory.OwnerCLI, "spec", "owner"))
	require.NoError(t, unstructured.SetNestedField(mi.Object, "uuid-1", "status", "instanceUUID"))
	client, fake := fakeClusterClient(mi, claim)
	inv, err := inventory.GetRecord(context.Background(), client, "demo", "apps")
	require.NoError(t, err)

	out := captureOutput(t, func() {
		require.NoError(t, deleteResolvedInstance(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
			inv, nil, nil, func(*controllerClaims) bool { return true }, deleteFlags{SkipConfirm: true}, output.InstanceLogger("demo")))
	})

	assert.Contains(t, out, "uuid-other")
	for _, a := range fake.Actions() {
		assert.NotEqual(t, "transformerregistrations", map[bool]string{true: a.GetResource().Resource}[a.GetVerb() == "delete"])
	}
}

// A marked registration is kept like any other object, also when the mark comes
// while the question waits, and the dry run says what the delete does.
func TestDeleteProvider_AMarkedClaimStays(t *testing.T) {
	marked := func() *unstructured.Unstructured {
		claim := providerClaim()
		claim.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: "true"})
		return claim
	}
	kept := output.FormatResourceLine(inventory.KindTransformerRegistration, "", "apps.demo", output.StatusKept)

	t.Run("dry run", func(t *testing.T) {
		out, writes, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{DryRun: true}, nil, marked())

		require.NoError(t, err, out)
		assert.Contains(t, out, kept)
		assert.NotContains(t, out, "would delete TransformerRegistration")
		assert.Empty(t, writes)
	})
	t.Run("marked before", func(t *testing.T) {
		out, writes, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{ForceProvider: true}, nil, marked())

		require.NoError(t, err, out)
		assert.Contains(t, out, kept)
		assert.Contains(t, out, "kubectl delete transformerregistration apps.demo")
		assert.NotContains(t, writes, "delete transformerregistrations")
		assert.NotContains(t, writes, "patch transformerregistrations")
		assert.Contains(t, writes, "delete configmaps")
	})
	t.Run("marked during the question", func(t *testing.T) {
		out, writes, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{}, func(c *kubernetes.Client) {
			reads := 0
			c.Dynamic.(*fakedynamic.FakeDynamicClient).PrependReactor("get", "transformerregistrations",
				func(k8stesting.Action) (bool, runtime.Object, error) {
					reads++
					if reads == 1 {
						return true, providerClaim(), nil
					}
					return true, marked(), nil
				})
		}, providerClaim())

		require.NoError(t, err, out)
		assert.Contains(t, out, kept)
		assert.NotContains(t, writes, "delete transformerregistrations")
	})
}

// Only a denied write of a claim nothing records is a warning; any other
// failure stops before the software is deleted.
func TestDeleteProvider_AFailedClaimDeleteStopsTheDelete(t *testing.T) {
	_, writes, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{}, func(c *kubernetes.Client) {
		c.Dynamic.(*fakedynamic.FakeDynamicClient).PrependReactor("delete", "transformerregistrations",
			func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, apierrors.NewServiceUnavailable("down")
			})
	}, providerClaim())

	requireExitCode(t, err, opmexit.ExitConnectivityError)
	assert.NotContains(t, writes, "delete configmaps")
	assert.NotContains(t, writes, "delete moduleinstances", "the record is kept")
}

// An instance that starts to use the provider after the delete was judged
// keeps the claim held.
func TestDeleteProvider_UsersAreReadAgainBeforeTheFinalizerIsRemoved(t *testing.T) {
	lists := 0
	out, writes, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{}, func(c *kubernetes.Client) {
		listing(&lists, 3)(c)
		c.Dynamic.(*fakedynamic.FakeDynamicClient).PrependReactor("delete", "transformerregistrations",
			func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, nil })
	}, providerClaim())

	require.NoError(t, err, out)
	assert.NotContains(t, writes, "patch transformerregistrations")
	assert.Contains(t, out, "instances started to use it")
}

func TestDeleteProvider_ADeniedReadIsSaidOnce(t *testing.T) {
	deny := func(c *kubernetes.Client) {
		c.Dynamic.(*fakedynamic.FakeDynamicClient).PrependReactor("get", "transformerregistrations",
			func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, forbiddenRead("transformerregistrations", "apps.demo")
			})
	}
	out, _, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{}, deny)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(out, "could not check whether this instance is a provider"), out)
}

// controllerDelete runs the delete of a controller-managed provider against a
// running controller.
func controllerDelete(t *testing.T, flags deleteFlags, prune, stays bool) (writes []string, err error) {
	t.Helper()
	mi := moduleInstanceObj("apps", "demo")
	require.NoError(t, unstructured.SetNestedField(mi.Object, prune, "spec", "prune"))
	mi.SetFinalizers([]string{inventory.CleanupFinalizer})
	mi.Object["status"] = map[string]any{
		"inventory": map[string]any{"revision": int64(1), "entries": []any{
			map[string]any{"group": "opmodel.dev", "kind": inventory.KindTransformerRegistration, "name": "apps.demo", "v": "v1alpha1"},
		}},
		"conditions": []any{map[string]any{"type": "Ready", "status": "False", "reason": "DependentsRemain", "message": "held for other/shop"}},
	}
	client, fake := fakeClusterClient(append(runningControllerObjects(), mi, providerClaim(), consumer())...)
	if stays {
		fake.PrependReactor("delete", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, nil })
	}
	inv, err := inventory.GetRecord(context.Background(), client, "demo", "apps")
	require.NoError(t, err)
	flags.SkipConfirm, flags.Timeout = true, 100*time.Millisecond
	captureOutput(t, func() {
		err = deleteResolvedInstance(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
			inv, nil, nil, func(*controllerClaims) bool { return true }, flags, output.InstanceLogger("demo"))
	})
	for _, a := range fake.Actions() {
		if a.GetResource().Resource == "moduleinstances" && (a.GetVerb() == "patch" || a.GetVerb() == "delete") {
			writes = append(writes, a.GetVerb())
		}
	}
	return writes, err
}

func TestDeleteProvider_TheCommandAnnotatesBeforeTheDelete(t *testing.T) {
	writes, err := controllerDelete(t, deleteFlags{ForceProvider: true}, true, false)
	require.NoError(t, err)
	assert.Equal(t, []string{"patch", "delete"}, writes)
}

func TestDeleteProvider_AHeldDeletionSaysWhy(t *testing.T) {
	_, err := controllerDelete(t, deleteFlags{ForceProvider: true}, true, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "held for other/shop")
}

// The controller holds a provider in use whatever spec.prune says.
func TestDeleteProvider_RefusedWithoutPruneToo(t *testing.T) {
	writes, err := controllerDelete(t, deleteFlags{}, false, false)
	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.Empty(t, writes)

	writes, err = controllerDelete(t, deleteFlags{ForceProvider: true}, false, false)
	require.NoError(t, err)
	assert.Equal(t, []string{"patch", "delete"}, writes)
}

func TestDeleteProvider_AUserBeingDeletedDoesNotCount(t *testing.T) {
	leaving := consumer()
	leaving.SetFinalizers([]string{"opmodel.dev/cleanup"})
	now := metav1.Now()
	leaving.SetDeletionTimestamp(&now)

	out, _, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{}, nil, providerClaim(), leaving)

	require.NoError(t, err, out)
}

// A user whose own delete is held for its users still runs.
func TestDeleteProvider_AUserWhoseOwnDeleteIsHeldCounts(t *testing.T) {
	held := consumer()
	held.SetFinalizers([]string{"opmodel.dev/cleanup"})
	now := metav1.Now()
	held.SetDeletionTimestamp(&now)
	require.NoError(t, unstructured.SetNestedSlice(held.Object, []any{
		map[string]any{"type": "Ready", "status": "False", "reason": "DependentsRemain"},
	}, "status", "conditions"))

	_, writes, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{}, nil, providerClaim(), held)

	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.Contains(t, err.Error(), "other/shop")
	assert.Empty(t, writes)
}

// A registration that the controller refuses now serves nobody, also while it
// still carries the finalizer of an earlier acceptance.
func TestDeleteProvider_ARefusedRegistrationHasNoUsers(t *testing.T) {
	refused := providerClaim()
	require.NoError(t, unstructured.SetNestedField(refused.Object, false, "status", "accepted"))

	out, _, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{}, nil, refused, consumer())

	require.NoError(t, err, out)
}

// An instance that starts to use the provider after the delete was judged
// refuses it before the registration is deleted.
func TestDeleteProvider_AUserThatAppearsRefusesBeforeAnyDelete(t *testing.T) {
	lists := 0
	_, writes, err := providerDelete(t, inventory.OwnerCLI, deleteFlags{}, listing(&lists, 2), providerClaim())

	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.Contains(t, err.Error(), "other/shop")
	assert.Empty(t, writes)
}

// listing answers the list of instances with none until the from-th call.
func listing(calls *int, from int) func(*kubernetes.Client) {
	return func(c *kubernetes.Client) {
		c.Dynamic.(*fakedynamic.FakeDynamicClient).PrependReactor("list", "moduleinstances",
			func(k8stesting.Action) (bool, runtime.Object, error) {
				*calls++
				list := &unstructured.UnstructuredList{}
				if *calls >= from {
					list.Items = []unstructured.Unstructured{*consumer()}
				}
				return true, list, nil
			})
	}
}
