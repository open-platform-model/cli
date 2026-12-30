package controller

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

// markKeep marks a live object with opmodel.dev/keep=true, as kubectl does.
func markKeep(t *testing.T, fc *fakeCluster, gvr schema.GroupVersionResource, namespace, name string) {
	t.Helper()
	obj := fc.mustGet(gvr, namespace, name)
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[opmlabels.AnnotationKeep] = "true"
	obj.SetAnnotations(annotations)
	_, err := fc.client.ResourceClient(gvr, namespace).Update(context.Background(), obj, metav1.UpdateOptions{})
	require.NoError(t, err)
}

// A marked object stays and is counted as kept, apart from what is left
// behind, and it does not hold the record. Without a mark the count is zero.
func TestUninstall_CountsAMarkedObjectAsKept(t *testing.T) {
	const role = "opm-controller-manager-role"
	for name, opts := range map[string]UninstallOptions{
		"plain":               {},
		"--remove-finalizers": {RemoveFinalizers: true, Timeout: time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			fc := installedCluster(t)
			markKeep(t, fc, clusterRoleGVR, "", role)

			result, err := Uninstall(context.Background(), fc.client, opts)

			require.NoError(t, err)
			assert.Empty(t, result.Errors)
			assert.Equal(t, 2, result.Deleted, "ServiceAccount, Deployment")
			assert.Equal(t, 1, result.Kept)
			assert.Equal(t, 5, result.LeftBehind, "four CRDs and the Namespace")
			assert.True(t, fc.exists(clusterRoleGVR, "", role))
			assert.Nil(t, fc.record())
		})
	}

	result, err := Uninstall(context.Background(), installedCluster(t).client, UninstallOptions{})
	require.NoError(t, err)
	assert.Zero(t, result.Kept)
}

// A marked controller Deployment goes on running and would put the finalizer
// back, so nothing is changed.
func TestUninstall_RemoveFinalizersStopsAtAMarkedDeployment(t *testing.T) {
	fc := installedCluster(t, moduleInstanceFixture("default", "jellyfin", cleanupFinalizer))
	markKeep(t, fc, deploymentGVR, ControllerNamespace, ControllerDeploymentName)
	before := len(fc.Writes())

	_, err := Uninstall(context.Background(), fc.client, UninstallOptions{RemoveFinalizers: true, Timeout: time.Second})

	var notDeleted *NotDeletedError
	require.ErrorAs(t, err, &notDeleted)
	assert.Contains(t, err.Error(), opmlabels.AnnotationKeep)
	assert.Contains(t, err.Error(), "no ModuleInstance was changed")
	assert.Empty(t, fc.Writes()[before:])
	assert.Equal(t, []string{cleanupFinalizer}, finalizersOf(t, fc, "default", "jellyfin"))
	assert.NotNil(t, fc.record())
}
