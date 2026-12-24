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

func TestControllerAbsent(t *testing.T) {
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

	for _, tc := range []struct {
		name   string
		client *kubernetes.Client
		want   bool
	}{
		{"nothing there", newDynamicClient(), true},
		{"a Platform that no controller stamped", newDynamicClient(platform("")), true},
		{"a Platform that may not be read", forbid(newDynamicClient(), "platforms"), true},
		{"the Deployment", newDynamicClient(deployment(ControllerNamespace, ControllerDeploymentName, 1)), false},
		{"the Deployment, scaled to none", newDynamicClient(deployment(ControllerNamespace, ControllerDeploymentName, 0)), false},
		{"the earlier Deployment", newDynamicClient(deployment(EarlierControllerNamespace, EarlierControllerDeployment, 1)), false},
		{"a stamped Platform, so a controller ran from somewhere", newDynamicClient(platform("v1.3.0")), false},
		{"Deployments that may not be read", forbid(newDynamicClient(), "deployments"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, ControllerAbsent(context.Background(), tc.client))
		})
	}
}
