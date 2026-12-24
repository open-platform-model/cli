package inventory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestControllerAbsent(t *testing.T) {
	deployment := func(replicas int64) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "apps/v1", "kind": "Deployment",
			"metadata": map[string]any{"name": ControllerDeploymentName, "namespace": ControllerNamespace},
			"spec":     map[string]any{"replicas": replicas},
		}}
	}
	ctx := context.Background()

	assert.True(t, ControllerAbsent(ctx, newDynamicClient()), "no Deployment")
	assert.True(t, ControllerAbsent(ctx, newDynamicClient(deployment(0))), "scaled to none")
	assert.False(t, ControllerAbsent(ctx, newDynamicClient(deployment(1))), "not ready is not absent")
}
