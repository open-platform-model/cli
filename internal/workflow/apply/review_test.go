package apply

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"k8s.io/client-go/dynamic"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// ctxDynamic refuses a request whose context has ended, as a real client
// does and the fake does not.
type ctxDynamic struct{ dynamic.Interface }

func (d ctxDynamic) Resource(gvr schema.GroupVersionResource) dynamic.NamespaceableResourceInterface {
	res := d.Interface.Resource(gvr)
	return ctxNamespaceable{ctxResource{res}, res}
}

type ctxNamespaceable struct {
	ctxResource
	all dynamic.NamespaceableResourceInterface
}

func (r ctxNamespaceable) Namespace(ns string) dynamic.ResourceInterface {
	return ctxResource{r.all.Namespace(ns)}
}

type ctxResource struct{ dynamic.ResourceInterface }

func (r ctxResource) Patch(ctx context.Context, name string, pt types.PatchType, data []byte, o metav1.PatchOptions, sub ...string) (*unstructured.Unstructured, error) {
	obj, err := r.ResourceInterface.Patch(ctx, name, pt, data, o, sub...)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return obj, err
}

func (r ctxResource) Get(ctx context.Context, name string, o metav1.GetOptions, sub ...string) (*unstructured.Unstructured, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return r.ResourceInterface.Get(ctx, name, o, sub...)
}

func (c *applyCluster) honourContexts() { c.client.Dynamic = ctxDynamic{c.dyn} }

// The request in flight when the signal arrives finishes, and the record is
// written although the apply's context has ended.
func TestExecute_RequestInFlightAndRecordOutliveTheCancel(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster()
	cluster.honourContexts()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cluster.dyn.PrependReactor("patch", "configmaps", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if isDryRun(action) {
			return false, nil, nil
		}
		cancel()
		return false, nil, nil
	})

	require.Error(t, Execute(ctx, cluster.request(Options{}, "one", "two")))

	entries, written := cluster.writtenInventory(t)
	require.True(t, written)
	assert.Equal(t, []string{"one"}, entryNames(entries), "the request in flight finished")
}

// A signal during the prune still writes the record, with what was not pruned.
func TestExecute_CancelledPruneStillWritesTheRecord(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster(cliOwnedInstance("demo", "default", "stale"), renderedConfigMap("stale"))
	cluster.honourContexts()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cluster.dyn.PrependReactor("delete", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
		cancel()
		return true, nil, context.Canceled
	})

	captureStdout(t, func() {
		require.Error(t, Execute(ctx, cluster.request(Options{}, "one")))
	})

	entries, written := cluster.writtenInventory(t)
	require.True(t, written)
	assert.ElementsMatch(t, []string{"one", "stale"}, entryNames(entries))
}

func TestExecute_PartialRecordDropsWhatAnotherInstanceAdopted(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster(cliOwnedInstance("demo", "default", "keep", "gone"), renderedConfigMap("keep"), renderedConfigMap("gone"))
	cluster.setAdopt(t, "keep", "someone-else")
	cluster.refuseApply("bad", apierrors.NewForbidden(configMapGR, "bad", errors.New("denied")))

	require.Error(t, Execute(context.Background(), cluster.request(Options{}, "keep", "bad", "new")))

	entries, written := cluster.writtenInventory(t)
	require.True(t, written)
	assert.ElementsMatch(t, []string{"gone", "new"}, entryNames(entries))
}

func foreignConfigMap(name string, labels map[string]string) *unstructured.Unstructured {
	cm := renderedConfigMap(name)
	cm.SetLabels(labels)
	return cm
}

// --no-prune records only what a prune would delete: an object another tool
// or instance took over is not the instance's any more.
func TestExecute_NoPruneDoesNotRecordWhatIsNotTheInstances(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	helm := foreignConfigMap("helm", map[string]string{opmlabels.ManagedBy: "Helm"})
	other := foreignConfigMap("other", map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "uuid-2"})
	ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace",
		"metadata": map[string]any{"name": "apps", "labels": map[string]any{opmlabels.ManagedBy: "Helm"}}}}
	mine := ns.DeepCopy()
	mine.SetName("mine")
	mine.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI})
	entry := func(kind, namespace, name string) map[string]any {
		return map[string]any{"group": "", "kind": kind, "namespace": namespace, "name": name, "v": "v1"}
	}
	old := cliOwnedInstanceWith("demo", "default",
		entry("ConfigMap", "default", "keep"), entry("ConfigMap", "default", "helm"), entry("ConfigMap", "default", "other"),
		entry("ConfigMap", "default", "old"), entry("Namespace", "", "apps"), entry("Namespace", "", "mine"))
	old.Object["status"].(map[string]any)["instanceUUID"] = "uuid-1"
	cluster := newApplyCluster(old, renderedConfigMap("keep"), renderedConfigMap("old"), helm, other, ns, mine)

	captureStdout(t, func() {
		require.NoError(t, Execute(context.Background(), cluster.request(Options{NoPrune: true}, "keep")))
	})

	entries, written := cluster.writtenInventory(t)
	require.True(t, written)
	assert.ElementsMatch(t, []string{"keep", "old", "mine"}, entryNames(entries))
}

func TestExecute_FixedFieldOfACRDOrAVolumeSuggestsNoBlindDelete(t *testing.T) {
	cases := map[string]struct {
		apiVersion, kind, group string
		want                    []string
		never                   string
	}{
		"definition": {apiVersion: "apiextensions.k8s.io/v1", kind: "CustomResourceDefinition", group: "apiextensions.k8s.io",
			want: []string{"every object of that kind"}, never: "kubectl delete"},
		"volume": {apiVersion: "v1", kind: "PersistentVolume", want: []string{"kubectl delete persistentvolume x", "data can be lost"}},
		"claim":  {apiVersion: "v1", kind: "PersistentVolumeClaim", want: []string{"kubectl delete persistentvolumeclaim x", "data can be lost"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			logBuf := captureLog(t)
			cluster := newApplyCluster()
			cluster.dyn.PrependReactor("patch", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
				if action.(k8stesting.PatchAction).GetName() != "x" || isDryRun(action) {
					return false, nil, nil
				}
				return true, nil, apierrors.NewInvalid(schema.GroupKind{Group: c.group, Kind: c.kind}, "x", field.ErrorList{
					field.Invalid(field.NewPath("spec", "scope"), "v", "field is immutable"),
				})
			})
			req := cluster.request(Options{})
			req.Result.Resources = []*unstructured.Unstructured{{Object: map[string]any{
				"apiVersion": c.apiVersion, "kind": c.kind, "metadata": map[string]any{"name": "x"},
			}}}

			require.Error(t, Execute(context.Background(), req))

			for _, w := range c.want {
				assert.Contains(t, logBuf.String(), w)
			}
			if c.never != "" {
				assert.NotContains(t, logBuf.String(), c.never)
			}
		})
	}
}

func TestExecute_CreateNamespaceIsNamedOnlyForTheInstancesOwn(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster()
	cluster.refuseApply("one", apierrors.NewNotFound(schema.GroupResource{Resource: "namespaces"}, "monitoring"))

	require.Error(t, Execute(context.Background(), cluster.request(Options{}, "one")))

	assert.Contains(t, logBuf.String(), "kubectl create namespace monitoring")
	assert.NotContains(t, logBuf.String(), "--create-namespace")
}

// failsLater resolves the kinds of group twice, for the checks before the
// apply (the ownership guard and the dry run), and then fails discovery for
// them.
type failsLater struct {
	kubernetes.ResourceResolver
	group string
	calls int
}

func (f *failsLater) ResourceFor(ctx context.Context, gvk schema.GroupVersionKind) (schema.GroupVersionResource, error) {
	if gvk.Group != f.group {
		return f.ResourceResolver.ResourceFor(ctx, gvk)
	}
	f.calls++
	if f.calls <= 2 {
		return gvk.GroupVersion().WithResource("things"), nil
	}
	return schema.GroupVersionResource{}, &kubernetes.DiscoveryError{GroupVersion: gvk.GroupVersion(), Err: errors.New("down")}
}

// A refused object is printed also when the apply then stops on another error.
func TestExecute_RefusedObjectIsPrintedWhenTheApplyStops(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster()
	cluster.refuseApply("bad", apierrors.NewForbidden(configMapGR, "bad", errors.New("denied by policy")))
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(time.Hour))
	defer cancel()
	req := cluster.request(Options{}, "bad")
	req.Result.Resources = append(req.Result.Resources, &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "unknown.example/v1", "kind": "Thing", "metadata": map[string]any{"name": "t", "namespace": "default"},
	}})
	req.K8sClient.Resources = &failsLater{ResourceResolver: req.K8sClient.Resources, group: "unknown.example"}

	require.Error(t, Execute(ctx, req))

	assert.Contains(t, logBuf.String(), "denied by policy")
}

// A run that used up its time says so, and why.
func TestExecute_DeadlineReadsAsATimeout(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	cluster.dyn.PrependReactor("patch", "configmaps", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if isDryRun(action) {
			return false, nil, nil
		}
		<-ctx.Done()
		// Execute checks a context derived from ctx, which is canceled a moment
		// after ctx.
		time.Sleep(20 * time.Millisecond)
		return false, nil, nil
	})

	err := Execute(ctx, cluster.request(Options{}, "one", "two"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "apply timed out")
	assert.Contains(t, err.Error(), context.DeadlineExceeded.Error())
}

func TestExecute_DeniedClusterGateExits4(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster()
	cluster.dyn.PrependReactor("get", "customresourcedefinitions", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewUnauthorized("token expired")
	})

	err := Execute(context.Background(), cluster.request(Options{}, "one"))

	requireExitCode(t, err, opmexit.ExitPermissionDenied)
}

// After a move to a new identity a partial apply records both, so that delete
// removes the objects of either.
func TestExecute_PartialApplyAfterAMoveRecordsBothIdentities(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	old := cliOwnedInstance("demo", "default", "keep")
	old.Object["status"].(map[string]any)["instanceUUID"] = "uuid-old"
	cluster := newApplyCluster(old, renderedConfigMap("keep"))
	cluster.refuseApply("bad", apierrors.NewForbidden(configMapGR, "bad", errors.New("denied")))

	require.Error(t, Execute(context.Background(), cluster.request(Options{}, "bad", "new")))

	status := cluster.writtenDocument(t, "status")["status"].(map[string]any)
	assert.Equal(t, "uuid-1", status["instanceUUID"])
	assert.Equal(t, "uuid-old", status["previousInstanceUUID"])
}

// A full apply that leaves nothing of the earlier identity recorded settles
// the change; one that keeps a skipped object does not.
func TestExecute_PreviousIdentityStaysWhileItsObjectsAreRecorded(t *testing.T) {
	for _, noPrune := range []bool{false, true} {
		withReleasedCLIVersion(t)
		captureLog(t)
		old := cliOwnedInstance("demo", "default", "stale")
		old.Object["status"].(map[string]any)["instanceUUID"] = "uuid-old"
		cluster := newApplyCluster(old, renderedConfigMap("stale"))

		captureStdout(t, func() {
			require.NoError(t, Execute(context.Background(), cluster.request(Options{NoPrune: noPrune}, "new")))
		})

		status := cluster.writtenDocument(t, "status")["status"].(map[string]any)
		if noPrune {
			assert.Equal(t, "uuid-old", status["previousInstanceUUID"])
		} else {
			assert.NotContains(t, status, "previousInstanceUUID")
		}
	}
}
