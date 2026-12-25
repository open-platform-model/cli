package inventory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

func TestFindController(t *testing.T) {
	deployment := func(namespace, name string, replicas int64) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "apps/v1", "kind": "Deployment",
			"metadata": map[string]any{"name": name, "namespace": namespace},
			"spec":     map[string]any{"replicas": replicas},
		}}
	}
	platform := func(version string) *unstructured.Unstructured {
		obj := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": PlatformGVR.Group + "/" + PlatformGVR.Version, "kind": "Platform",
			"metadata": map[string]any{"name": PlatformSingletonName},
		}}
		if version != "" {
			obj.Object["status"] = map[string]any{"controllerVersion": version}
		}
		return obj
	}
	forbid := func(client *kubernetes.Client, resource string) *kubernetes.Client {
		client.Dynamic.(*dynamicfake.FakeDynamicClient).PrependReactor("get", resource,
			func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, apierrors.NewForbidden(deploymentGVR.GroupResource(), "x", nil)
			})
		return client
	}

	unavailable := func(client *kubernetes.Client, resource string) *kubernetes.Client {
		client.Dynamic.(*dynamicfake.FakeDynamicClient).PrependReactor("get", resource,
			func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, apierrors.NewServiceUnavailable("the server is busy")
			})
		return client
	}

	for _, tc := range []struct {
		name   string
		client *kubernetes.Client
		want   ControllerPresence
	}{
		{"nothing there", newDynamicClient(), ControllerAbsent},
		{"a Platform that no controller stamped", newDynamicClient(platform("")), ControllerAbsent},
		{"a Platform that may not be read", forbid(newDynamicClient(), "platforms"), ControllerAssumed},
		{"a Platform read that fails", unavailable(newDynamicClient(), "platforms"), ControllerAssumed},
		{"the Deployment", newDynamicClient(deployment(ControllerNamespace, ControllerDeploymentName, 1)), ControllerAssumed},
		{"the Deployment, scaled to none", newDynamicClient(deployment(ControllerNamespace, ControllerDeploymentName, 0)), ControllerScaledToZero},
		{"the earlier Deployment, scaled to none", newDynamicClient(deployment(EarlierControllerNamespace, EarlierControllerDeployment, 0)), ControllerScaledToZero},
		{"one scaled to none beside one that runs", newDynamicClient(deployment(ControllerNamespace, ControllerDeploymentName, 0), deployment(EarlierControllerNamespace, EarlierControllerDeployment, 1)), ControllerAssumed},
		{"the earlier Deployment", newDynamicClient(deployment(EarlierControllerNamespace, EarlierControllerDeployment, 1)), ControllerAssumed},
		{"a stamped Platform, so a controller ran from somewhere", newDynamicClient(platform("v1.3.0")), ControllerNotFound},
		{"Deployments that may not be read", forbid(newDynamicClient(), "deployments"), ControllerAssumed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := FindController(context.Background(), tc.client)
			assert.Equal(t, tc.want, got)
		})
	}
}

// The warning names the Deployment that is scaled to none.
func TestFindController_ScaledToZeroNamesTheCommand(t *testing.T) {
	client := newDynamicClient(&unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": ControllerDeploymentName, "namespace": ControllerNamespace},
		"spec":     map[string]any{"replicas": int64(0)},
	}})

	_, warning := FindController(context.Background(), client)

	assert.Equal(t, "the opm controller is scaled to zero, so nothing applies this change: "+
		"kubectl -n opm-system scale deploy opm-controller-manager --replicas=1", warning)
}
