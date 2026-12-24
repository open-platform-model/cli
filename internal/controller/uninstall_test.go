package controller

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

func moduleInstanceFixture(namespace, name string, finalizers ...string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "opmodel.dev/v1alpha1",
		"kind":       "ModuleInstance",
		"metadata": map[string]any{
			"name":      name,
			"namespace": namespace,
		},
	}}
	if len(finalizers) > 0 {
		fs := make([]any, len(finalizers))
		for i, f := range finalizers {
			fs[i] = f
		}
		_ = unstructured.SetNestedSlice(obj.Object, fs, "metadata", "finalizers")
	}
	return obj
}

func TestCheckFinalizerGuard_FindsOnlyArmedInstances(t *testing.T) {
	armedInst := moduleInstanceFixture("default", "jellyfin", cleanupFinalizer, "example.com/foreign")
	cleanInst := moduleInstanceFixture("default", "redis")
	client := fakeClientWith(armedInst, cleanInst)

	armed, err := CheckFinalizerGuard(context.Background(), client)
	require.NoError(t, err)
	require.Len(t, armed, 1)
	assert.Equal(t, ArmedInstance{Namespace: "default", Name: "jellyfin"}, armed[0])
}

func TestCheckFinalizerGuard_NoInstancesReturnsEmpty(t *testing.T) {
	client := fakeClientWith()
	armed, err := CheckFinalizerGuard(context.Background(), client)
	require.NoError(t, err)
	assert.Empty(t, armed)
}

func TestCheckFinalizerGuard_ListFailureFailsClosed(t *testing.T) {
	client := fakeClientWith()
	fake, ok := client.Dynamic.(interface {
		PrependReactor(verb, resource string, reaction k8stesting.ReactionFunc)
	})
	require.True(t, ok)
	fake.PrependReactor("list", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("forbidden: user cannot list moduleinstances")
	})

	_, err := CheckFinalizerGuard(context.Background(), client)
	require.Error(t, err)
	assert.ErrorContains(t, err, "listing moduleinstances")
}

func TestFinalizerGuardError_NamesArmedInstances(t *testing.T) {
	err := &FinalizerGuardError{Armed: []ArmedInstance{{Namespace: "default", Name: "jellyfin"}}}
	assert.ErrorContains(t, err, "default/jellyfin")
	assert.ErrorContains(t, err, "--remove-finalizers")
	assert.ErrorContains(t, err, cleanupFinalizer)
}

// Uninstall builds the error with no Action or Remedy; its message stays as it
// always was.
func TestFinalizerGuardError_DefaultsToUninstall(t *testing.T) {
	err := &FinalizerGuardError{Armed: []ArmedInstance{{Namespace: "default", Name: "jellyfin"}, {Namespace: "media", Name: "sonarr"}}}
	assert.EqualError(t, err,
		"refusing to uninstall: 2 instance(s) still carry the opmodel.dev/cleanup finalizer: default/jellyfin, media/sonarr (use --remove-finalizers to proceed; this orphans their workloads)")
}

func TestFinalizerGuardError_NamesActionTargetAndRemedy(t *testing.T) {
	target := ArmedInstance{Namespace: "opm-system", Name: "opm-controller"}
	err := &FinalizerGuardError{
		Armed:  []ArmedInstance{{Namespace: "default", Name: "hello"}, target},
		Action: "delete opm-system/opm-controller, which deploys the controller",
		Target: target,
		Remedy: "run 'opm controller uninstall --remove-finalizers' to remove that finalizer, orphaning their workloads, then retry",
	}
	assert.EqualError(t, err,
		"refusing to delete opm-system/opm-controller, which deploys the controller: 2 instance(s) still carry the opmodel.dev/cleanup finalizer: "+
			"default/hello, opm-system/opm-controller (the instance being deleted) "+
			"(run 'opm controller uninstall --remove-finalizers' to remove that finalizer, orphaning their workloads, then retry)")
}

func TestOwnInstanceOwnerError_NamesSignalAndRemedy(t *testing.T) {
	err := &OwnInstanceOwnerError{Namespace: "opm-system", Name: "opm-controller", Signal: SignalCoordinates}
	msg := err.Error()
	assert.Contains(t, msg, "refusing to delete opm-system/opm-controller")
	assert.Contains(t, msg, "matched by coordinates")
	assert.Contains(t, msg, "controller-owned")
	assert.Contains(t, msg, "set spec.owner to cli")
	assert.Contains(t, msg, `kubectl patch moduleinstance opm-controller -n opm-system --type=merge -p '{"spec":{"owner":"cli"}}'`)
}

func TestRemoveCleanupFinalizer_RemovesOnlyTheCleanupFinalizer(t *testing.T) {
	inst := moduleInstanceFixture("default", "jellyfin", cleanupFinalizer, "example.com/foreign")
	client := fakeClientWith(inst)

	armed := []ArmedInstance{{Namespace: "default", Name: "jellyfin"}}
	err := RemoveCleanupFinalizer(context.Background(), client, armed)
	require.NoError(t, err)

	live, err := client.Dynamic.Resource(moduleInstanceGVR).Namespace("default").Get(context.Background(), "jellyfin", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, []string{"example.com/foreign"}, live.GetFinalizers())
}

func TestRemoveCleanupFinalizer_MissingFinalizerIsANoop(t *testing.T) {
	inst := moduleInstanceFixture("default", "jellyfin", "example.com/foreign")
	client := fakeClientWith(inst)

	armed := []ArmedInstance{{Namespace: "default", Name: "jellyfin"}}
	err := RemoveCleanupFinalizer(context.Background(), client, armed)
	require.NoError(t, err)

	live, err := client.Dynamic.Resource(moduleInstanceGVR).Namespace("default").Get(context.Background(), "jellyfin", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, []string{"example.com/foreign"}, live.GetFinalizers())
}

func TestRemoveCleanupFinalizer_MultipleInstances(t *testing.T) {
	instA := moduleInstanceFixture("default", "jellyfin", cleanupFinalizer)
	instB := moduleInstanceFixture("media", "seerr", cleanupFinalizer, "example.com/foreign")
	client := fakeClientWith(instA, instB)

	armed := []ArmedInstance{
		{Namespace: "default", Name: "jellyfin"},
		{Namespace: "media", Name: "seerr"},
	}
	require.NoError(t, RemoveCleanupFinalizer(context.Background(), client, armed))

	liveA, err := client.Dynamic.Resource(moduleInstanceGVR).Namespace("default").Get(context.Background(), "jellyfin", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Empty(t, liveA.GetFinalizers())

	liveB, err := client.Dynamic.Resource(moduleInstanceGVR).Namespace("media").Get(context.Background(), "seerr", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, []string{"example.com/foreign"}, liveB.GetFinalizers())
}

func TestRemoveCleanupFinalizer_ContinuesPastAFailureAndReturnsCombinedError(t *testing.T) {
	instA := moduleInstanceFixture("default", "jellyfin", cleanupFinalizer)
	instB := moduleInstanceFixture("media", "seerr", cleanupFinalizer)
	client := fakeClientWith(instA, instB)

	fake, ok := client.Dynamic.(interface {
		PrependReactor(verb, resource string, reaction k8stesting.ReactionFunc)
	})
	require.True(t, ok)
	fake.PrependReactor("patch", "moduleinstances", func(action k8stesting.Action) (bool, runtime.Object, error) {
		patchAction, ok := action.(k8stesting.PatchAction)
		if ok && patchAction.GetName() == "jellyfin" {
			return true, nil, errors.New("transient conflict")
		}
		return false, nil, nil
	})

	armed := []ArmedInstance{
		{Namespace: "default", Name: "jellyfin"},
		{Namespace: "media", Name: "seerr"},
	}
	err := RemoveCleanupFinalizer(context.Background(), client, armed)
	require.Error(t, err)
	assert.ErrorContains(t, err, "default/jellyfin")

	// The failing instance is untouched.
	liveA, getErr := client.Dynamic.Resource(moduleInstanceGVR).Namespace("default").Get(context.Background(), "jellyfin", metav1.GetOptions{})
	require.NoError(t, getErr)
	assert.Equal(t, []string{cleanupFinalizer}, liveA.GetFinalizers())

	// The later instance still got processed despite the earlier failure —
	// the loop no longer aborts on the first error.
	liveB, getErr := client.Dynamic.Resource(moduleInstanceGVR).Namespace("media").Get(context.Background(), "seerr", metav1.GetOptions{})
	require.NoError(t, getErr)
	assert.Empty(t, liveB.GetFinalizers())
}

// "Uninstall after a module install": every recorded object except the CRDs
// and the Namespace, then the record.
func TestUninstall_DeletesTheRecordedInventory(t *testing.T) {
	releasedCLI(t)
	fastPolling(t)
	fc := newFakeCluster(t)
	_, err := install(t, fc, &fakeRender{objs: moduleObjects(renderOpts{})}, PlanOptions{})
	require.NoError(t, err)

	result, err := Uninstall(context.Background(), fc.client, UninstallOptions{})
	require.NoError(t, err)
	assert.Empty(t, result.Errors)
	assert.Equal(t, 3, result.Deleted, "ClusterRole, ServiceAccount, Deployment")
	assert.Equal(t, 5, result.LeftBehind, "four CRDs and the Namespace")

	assert.False(t, fc.exists(deploymentGVR, ControllerNamespace, ControllerDeploymentName))
	assert.False(t, fc.exists(clusterRoleGVR, "", "opm-controller-manager-role"))
	assert.True(t, fc.exists(namespaceGVR, "", ControllerNamespace))
	for _, crd := range CRDNames() {
		assert.True(t, fc.exists(crdGVR, "", crd))
	}
	assert.Nil(t, fc.record(), "the record is deleted last")
}

// "Recorded object adopted by another instance is left behind": uninstall
// does not delete it, counts it, and still deletes the record.
func TestUninstall_LeavesAnObjectAdoptedByAnotherInstance(t *testing.T) {
	releasedCLI(t)
	fastPolling(t)
	fc := newFakeCluster(t)
	_, err := install(t, fc, &fakeRender{objs: moduleObjects(renderOpts{})}, PlanOptions{})
	require.NoError(t, err)

	role := fc.mustGet(clusterRoleGVR, "", "opm-controller-manager-role")
	role.SetAnnotations(map[string]string{opmlabels.AnnotationAdopt: "uuid-of-another-instance"})
	_, err = fc.client.ResourceClient(clusterRoleGVR, "").Update(context.Background(), role, metav1.UpdateOptions{})
	require.NoError(t, err)

	result, err := Uninstall(context.Background(), fc.client, UninstallOptions{})
	require.NoError(t, err)
	assert.Empty(t, result.Errors)
	assert.Equal(t, 2, result.Deleted, "ServiceAccount, Deployment")
	assert.Equal(t, 6, result.LeftBehind, "four CRDs, the Namespace and the adopted ClusterRole")
	assert.True(t, fc.exists(clusterRoleGVR, "", "opm-controller-manager-role"), "the adopted ClusterRole is still there")
	assert.Nil(t, fc.record(), "a left-behind object does not keep the record")
}

// "Object an older release installed is removed".
func TestUninstall_RemovesWhatAnOlderReleaseRecorded(t *testing.T) {
	releasedCLI(t)
	fastPolling(t)
	fc := newFakeCluster(t)
	_, err := install(t, fc, &fakeRender{objs: moduleObjects(renderOpts{extraRole: "opm-controller-old-role"})}, PlanOptions{})
	require.NoError(t, err)

	_, err = Uninstall(context.Background(), fc.client, UninstallOptions{})
	require.NoError(t, err)
	assert.False(t, fc.exists(clusterRoleGVR, "", "opm-controller-old-role"))
}

// "No record": nothing is deleted.
func TestUninstall_NoRecordDeletesNothing(t *testing.T) {
	fc := newFakeCluster(t, deploymentFixture(true))

	result, err := Uninstall(context.Background(), fc.client, UninstallOptions{})
	require.Error(t, err)
	assert.Nil(t, result)
	var noRecord *NoRecordError
	require.ErrorAs(t, err, &noRecord)
	assert.Contains(t, err.Error(), "opm controller install")
	assert.Empty(t, fc.Writes())
	assert.True(t, fc.exists(deploymentGVR, ControllerNamespace, ControllerDeploymentName))
}

// "Re-running uninstall": absent objects count as deleted, then the record.
func TestUninstall_ReRunDeletesTheRecord(t *testing.T) {
	releasedCLI(t)
	fastPolling(t)
	fc := newFakeCluster(t)
	r := &fakeRender{objs: moduleObjects(renderOpts{})}
	_, err := install(t, fc, r, PlanOptions{})
	require.NoError(t, err)
	for _, obj := range r.objs {
		if obj.GetKind() == kindCustomResourceDefinition || obj.GetKind() == kindNamespace {
			continue
		}
		require.NoError(t, fc.client.ResourceClient(kubetest.GVR(obj), obj.GetNamespace()).
			Delete(context.Background(), obj.GetName(), metav1.DeleteOptions{}))
	}

	result, err := Uninstall(context.Background(), fc.client, UninstallOptions{})
	require.NoError(t, err)
	assert.Equal(t, 0, result.Deleted)
	assert.Empty(t, result.Errors)
	assert.Nil(t, fc.record())
}

func TestUninstall_RefusesWhenArmedAndRemoveFinalizersFalse(t *testing.T) {
	inst := moduleInstanceFixture("default", "jellyfin", cleanupFinalizer)
	fc := newFakeCluster(t, inst, controllerRecord("cli", nil))

	result, err := Uninstall(context.Background(), fc.client, UninstallOptions{RemoveFinalizers: false})
	require.Error(t, err)
	assert.Nil(t, result)
	var guardErr *FinalizerGuardError
	require.ErrorAs(t, err, &guardErr)
	assert.Equal(t, []ArmedInstance{{Namespace: "default", Name: "jellyfin"}}, guardErr.Armed)
	assert.Empty(t, fc.Writes())
}

func TestUninstall_RemoveFinalizersPartialFailureDoesNotDeleteResources(t *testing.T) {
	instA := moduleInstanceFixture("default", "jellyfin", cleanupFinalizer)
	instB := moduleInstanceFixture("media", "seerr", cleanupFinalizer)
	fc := installedCluster(t, instA, instB)
	fc.fake.PrependReactor("patch", "moduleinstances", func(action k8stesting.Action) (bool, runtime.Object, error) {
		patchAction, ok := action.(k8stesting.PatchAction)
		if ok && patchAction.GetName() == "jellyfin" {
			return true, nil, errors.New("transient conflict")
		}
		return false, nil, nil
	})

	result, err := Uninstall(context.Background(), fc.client, UninstallOptions{RemoveFinalizers: true})
	require.Error(t, err)
	assert.Nil(t, result)
	assert.ErrorContains(t, err, "default/jellyfin")

	liveB, getErr := fc.client.Dynamic.Resource(moduleInstanceGVR).Namespace("media").Get(context.Background(), "seerr", metav1.GetOptions{})
	require.NoError(t, getErr)
	assert.Empty(t, liveB.GetFinalizers())
	assert.NotNil(t, fc.record(), "the record is kept")
	assert.True(t, fc.exists(clusterRoleGVR, "", "opm-controller-manager-role"), "only the Deployment was deleted")
}

func TestUninstall_RemoveFinalizersStripsAndProceeds(t *testing.T) {
	releasedCLI(t)
	fastPolling(t)
	fc := newFakeCluster(t, moduleInstanceFixture("default", "jellyfin", cleanupFinalizer))
	_, err := install(t, fc, &fakeRender{objs: moduleObjects(renderOpts{})}, PlanOptions{})
	require.NoError(t, err)

	result, err := Uninstall(context.Background(), fc.client, UninstallOptions{RemoveFinalizers: true})
	require.NoError(t, err)
	assert.Equal(t, 3, result.Deleted)

	live, err := fc.client.Dynamic.Resource(moduleInstanceGVR).Namespace("default").Get(context.Background(), "jellyfin", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Empty(t, live.GetFinalizers())
	assert.False(t, fc.exists(deploymentGVR, ControllerNamespace, ControllerDeploymentName))
}

// "Unreadable recorded object": a recorded object whose read fails with an
// error other than NotFound is a per-object error, the readable objects are
// still deleted, and the record is kept so the uninstall is not reported as
// done and a re-run retries.
func TestUninstall_UnreadableObjectKeepsTheRecord(t *testing.T) {
	releasedCLI(t)
	fastPolling(t)
	fc := newFakeCluster(t)
	_, err := install(t, fc, &fakeRender{objs: moduleObjects(renderOpts{})}, PlanOptions{})
	require.NoError(t, err)

	forbid := true
	fc.fake.PrependReactor("get", "clusterroles", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if !forbid {
			return false, nil, nil
		}
		get := action.(k8stesting.GetAction)
		return true, nil, apierrors.NewForbidden(clusterRoleGVR.GroupResource(), get.GetName(), errors.New("no RBAC"))
	})

	result, err := Uninstall(context.Background(), fc.client, UninstallOptions{})
	forbid = false
	require.NoError(t, err)
	require.Len(t, result.Errors, 1)
	assert.ErrorContains(t, result.Errors[0], "opm-controller-manager-role")
	assert.Equal(t, 2, result.Deleted, "ServiceAccount, Deployment")

	assert.False(t, fc.exists(deploymentGVR, ControllerNamespace, ControllerDeploymentName))
	assert.True(t, fc.exists(clusterRoleGVR, "", "opm-controller-manager-role"), "the unreadable object is not deleted")
	assert.NotNil(t, fc.record(), "the record is kept and still tracks the unreadable object")
}

// "Forbidden record delete": every recorded object is deleted and the delete
// of the record then fails. Uninstall returns the error, with the cause
// reachable, so the command reports no uninstall; the record stays.
func TestUninstall_FailedRecordDeleteIsAnError(t *testing.T) {
	releasedCLI(t)
	fastPolling(t)
	fc := newFakeCluster(t)
	_, err := install(t, fc, &fakeRender{objs: moduleObjects(renderOpts{})}, PlanOptions{})
	require.NoError(t, err)

	fc.fake.PrependReactor("delete", moduleInstanceGVR.Resource, func(action k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(moduleInstanceGVR.GroupResource(), ControllerInstanceName, errors.New("no RBAC"))
	})

	result, err := Uninstall(context.Background(), fc.client, UninstallOptions{})
	require.Error(t, err)
	assert.Nil(t, result)
	assert.True(t, apierrors.IsForbidden(err), "the cause is reachable through unwrapping")
	assert.Contains(t, err.Error(), ControllerNamespace+"/"+ControllerInstanceName)
	assert.Contains(t, err.Error(), "the record remains")
	assert.Contains(t, err.Error(), "re-running is safe")

	assert.False(t, fc.exists(deploymentGVR, ControllerNamespace, ControllerDeploymentName), "the recorded objects are deleted")
	assert.False(t, fc.exists(clusterRoleGVR, "", "opm-controller-manager-role"))
	assert.NotNil(t, fc.record(), "the record is still there")
}

// "Recorded objects are deleted in the plan's order": the controller
// Deployment before its ServiceAccount and ClusterRole, each delete with
// foreground propagation and a precondition on the UID that was read.
func TestUninstall_DeletesInThePlansOrder(t *testing.T) {
	releasedCLI(t)
	fastPolling(t)
	fc := newFakeCluster(t)
	_, err := install(t, fc, &fakeRender{objs: moduleObjects(renderOpts{})}, PlanOptions{})
	require.NoError(t, err)
	fc.fake.ClearActions()

	_, err = Uninstall(context.Background(), fc.client, UninstallOptions{})
	require.NoError(t, err)

	var order []string
	for _, a := range fc.fake.Actions() {
		d, ok := a.(k8stesting.DeleteAction)
		if !ok || d.GetResource().Resource == moduleInstancesResource {
			continue
		}
		order = append(order, d.GetResource().Resource)
		opts := d.GetDeleteOptions()
		require.NotNil(t, opts.PropagationPolicy)
		assert.Equal(t, metav1.DeletePropagationForeground, *opts.PropagationPolicy)
		require.NotNil(t, opts.Preconditions, "each delete carries the UID of the object that was read")
		require.NotNil(t, opts.Preconditions.UID)
		assert.NotEmpty(t, *opts.Preconditions.UID)
	}
	require.Len(t, order, 3)
	assert.Equal(t, "deployments", order[0], "highest weight first: %v", order)
	assert.ElementsMatch(t, []string{"serviceaccounts", "clusterroles"}, order[1:])
}

// installedCluster is a fake cluster with objs and an installed controller.
func installedCluster(t *testing.T, objs ...*unstructured.Unstructured) *fakeCluster {
	t.Helper()
	releasedCLI(t)
	fastPolling(t)
	fc := newFakeCluster(t, objs...)
	_, err := install(t, fc, &fakeRender{objs: moduleObjects(renderOpts{})}, PlanOptions{})
	require.NoError(t, err)
	return fc
}

// podFixture is a pod in the controller's namespace that the ReplicaSet of the
// Deployment deployment owns.
func podFixture(deployment, name string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1",
		"kind":       "Pod",
		"metadata": map[string]any{
			"name":      name,
			"namespace": ControllerNamespace,
			"labels":    map[string]any{"pod-template-hash": "7d9f"},
			"ownerReferences": []any{map[string]any{
				"apiVersion": "apps/v1", "kind": "ReplicaSet", "name": deployment + "-7d9f", "uid": "rs-uid", "controller": true,
			}},
		},
	}}
}

func finalizersOf(t *testing.T, fc *fakeCluster, namespace, name string) []string {
	t.Helper()
	return fc.mustGet(moduleInstanceGVR, namespace, name).GetFinalizers()
}

// "Finalizers are removed after the controller stopped": the Deployment is
// deleted, its pods are waited out, and only then is any instance patched. An
// instance that was armed while the controller stopped is stripped too, and a
// pod of another workload does not hold the wait.
func TestUninstall_RemoveFinalizersStopsTheControllerFirst(t *testing.T) {
	pod := podFixture(ControllerDeploymentName, "opm-controller-manager-7d9f-abcde")
	fc := installedCluster(t,
		moduleInstanceFixture("default", "jellyfin", cleanupFinalizer),
		moduleInstanceFixture("media", "seerr"),
		pod, podFixture("other", "other-7d9f-abcde"))

	// The running controller arms one more instance just before it goes.
	fc.fake.PrependReactor("delete", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) {
		late := moduleInstanceFixture("media", "seerr", cleanupFinalizer)
		return false, nil, fc.fake.Tracker().Update(moduleInstanceGVR, late, "media")
	})
	podThereAtStrip := false
	fc.fake.PrependReactor("patch", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		if _, err := fc.fake.Tracker().Get(podGVR, ControllerNamespace, pod.GetName()); err == nil {
			podThereAtStrip = true
		}
		return false, nil, nil
	})
	deleteLater(t, fc.client, pod, 40*time.Millisecond)
	before := len(fc.Writes())

	result, err := Uninstall(context.Background(), fc.client, UninstallOptions{RemoveFinalizers: true, Timeout: 5 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, 3, result.Deleted, "ClusterRole, ServiceAccount, Deployment")
	assert.False(t, podThereAtStrip, "no finalizer is removed while a controller pod exists")

	writes := fc.Writes()[before:]
	stopped := slices.Index(writes, "delete deployments")
	stripped := slices.Index(writes, "patch moduleinstances")
	require.GreaterOrEqual(t, stopped, 0, "writes: %v", writes)
	assert.Equal(t, 0, stopped, "the Deployment delete is the first write: %v", writes)
	assert.Greater(t, stripped, stopped, "writes: %v", writes)
	assert.Empty(t, finalizersOf(t, fc, "default", "jellyfin"))
	assert.Empty(t, finalizersOf(t, fc, "media", "seerr"))
	assert.Nil(t, fc.record())
}

// "Controller pods outlive the timeout", then the re-run once they are gone.
func TestUninstall_RemoveFinalizersTimeoutChangesNoInstance(t *testing.T) {
	pod := podFixture(ControllerDeploymentName, "opm-controller-manager-7d9f-abcde")
	fc := installedCluster(t, moduleInstanceFixture("default", "jellyfin", cleanupFinalizer), pod)
	opts := UninstallOptions{RemoveFinalizers: true, Timeout: 50 * time.Millisecond}

	result, err := Uninstall(context.Background(), fc.client, opts)
	require.Error(t, err)
	assert.Nil(t, result)
	var stopErr *StopError
	require.ErrorAs(t, err, &stopErr)
	assert.Equal(t, []string{"Pod/" + pod.GetName() + " in " + ControllerNamespace}, stopErr.Remaining)
	assert.Contains(t, err.Error(), pod.GetName())
	assert.Contains(t, err.Error(), "no ModuleInstance was changed")
	assert.Contains(t, err.Error(), "run the command again")
	assert.Equal(t, []string{cleanupFinalizer}, finalizersOf(t, fc, "default", "jellyfin"))
	assert.NotNil(t, fc.record())
	assert.True(t, fc.exists(clusterRoleGVR, "", "opm-controller-manager-role"))

	// The Deployment is gone now; a re-run still waits for the pod.
	_, err = Uninstall(context.Background(), fc.client, opts)
	require.ErrorAs(t, err, &stopErr)
	assert.Equal(t, []string{cleanupFinalizer}, finalizersOf(t, fc, "default", "jellyfin"))

	require.NoError(t, fc.client.ResourceClient(podGVR, ControllerNamespace).Delete(context.Background(), pod.GetName(), metav1.DeleteOptions{}))
	_, err = Uninstall(context.Background(), fc.client, opts)
	require.NoError(t, err)
	assert.Empty(t, finalizersOf(t, fc, "default", "jellyfin"))
	assert.Nil(t, fc.record())
}

// "Controller Deployment already absent".
func TestUninstall_RemoveFinalizersWithTheDeploymentAlreadyGone(t *testing.T) {
	fc := installedCluster(t, moduleInstanceFixture("default", "jellyfin", cleanupFinalizer))
	require.NoError(t, fc.client.ResourceClient(deploymentGVR, ControllerNamespace).
		Delete(context.Background(), ControllerDeploymentName, metav1.DeleteOptions{}))

	result, err := Uninstall(context.Background(), fc.client, UninstallOptions{RemoveFinalizers: true, Timeout: time.Second})
	require.NoError(t, err)
	assert.Empty(t, result.Errors)
	assert.Equal(t, 2, result.Deleted, "ClusterRole, ServiceAccount")
	assert.Empty(t, finalizersOf(t, fc, "default", "jellyfin"))
	assert.Nil(t, fc.record())
}

// "Controller Deployment that uninstall may not delete": the controller would
// keep running, so nothing is changed.
func TestUninstall_RemoveFinalizersRefusesADeploymentItDoesNotDelete(t *testing.T) {
	fc := installedCluster(t, moduleInstanceFixture("default", "jellyfin", cleanupFinalizer))
	deploy := fc.mustGet(deploymentGVR, ControllerNamespace, ControllerDeploymentName)
	deploy.SetAnnotations(map[string]string{opmlabels.AnnotationAdopt: "uuid-of-another-instance"})
	_, err := fc.client.ResourceClient(deploymentGVR, ControllerNamespace).Update(context.Background(), deploy, metav1.UpdateOptions{})
	require.NoError(t, err)
	before := len(fc.Writes())

	_, err = Uninstall(context.Background(), fc.client, UninstallOptions{RemoveFinalizers: true, Timeout: time.Second})
	var notDeleted *NotDeletedError
	require.ErrorAs(t, err, &notDeleted)
	assert.Contains(t, err.Error(), "no ModuleInstance was changed")
	assert.Empty(t, fc.Writes()[before:])
}

// A Deployment that still carries the earlier identity the record keeps is the
// instance's, so the uninstall stops it.
func TestUninstall_RemoveFinalizersStopsADeploymentOfTheEarlierIdentity(t *testing.T) {
	ctx := context.Background()
	fc := installedCluster(t, moduleInstanceFixture("default", "jellyfin", cleanupFinalizer))
	deploy := fc.mustGet(deploymentGVR, ControllerNamespace, ControllerDeploymentName)
	labels := deploy.GetLabels()
	labels[opmlabels.ModuleInstanceUUID] = "uuid-before"
	deploy.SetLabels(labels)
	_, err := fc.client.ResourceClient(deploymentGVR, ControllerNamespace).Update(ctx, deploy, metav1.UpdateOptions{})
	require.NoError(t, err)
	record := fc.mustGet(moduleInstanceGVR, ControllerNamespace, ControllerInstanceName)
	require.NoError(t, unstructured.SetNestedField(record.Object, "uuid-before", "status", "previousInstanceUUID"))
	_, err = fc.client.ResourceClient(moduleInstanceGVR, ControllerNamespace).Update(ctx, record, metav1.UpdateOptions{})
	require.NoError(t, err)

	_, err = Uninstall(ctx, fc.client, UninstallOptions{RemoveFinalizers: true, Timeout: time.Second})
	require.NoError(t, err)
	assert.False(t, fc.exists(deploymentGVR, ControllerNamespace, ControllerDeploymentName))
	assert.Empty(t, finalizersOf(t, fc, "default", "jellyfin"))
}

// The same for a running Deployment the record does not list.
func TestUninstall_RemoveFinalizersRefusesAnUnrecordedDeployment(t *testing.T) {
	fc := newFakeCluster(t, moduleInstanceFixture("default", "jellyfin", cleanupFinalizer),
		controllerRecord("cli", nil), deploymentFixture(true))

	_, err := Uninstall(context.Background(), fc.client, UninstallOptions{RemoveFinalizers: true, Timeout: time.Second})
	var notDeleted *NotDeletedError
	require.ErrorAs(t, err, &notDeleted)
	assert.Empty(t, fc.Writes())
}

// "Unreadable controller Deployment": the command cannot tell whether the
// controller runs, so nothing is changed.
func TestUninstall_RemoveFinalizersUnreadableDeploymentChangesNothing(t *testing.T) {
	fc := installedCluster(t, moduleInstanceFixture("default", "jellyfin", cleanupFinalizer))
	fc.fake.PrependReactor("get", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(deploymentGVR.GroupResource(), ControllerDeploymentName, errors.New("no RBAC"))
	})
	before := len(fc.Writes())

	_, err := Uninstall(context.Background(), fc.client, UninstallOptions{RemoveFinalizers: true, Timeout: time.Second})
	require.Error(t, err)
	assert.True(t, apierrors.IsForbidden(err))
	assert.Empty(t, fc.Writes()[before:])
}
