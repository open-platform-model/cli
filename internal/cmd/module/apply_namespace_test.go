package modulecmd

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
)

// clusterWith is a cluster that records an instance "web" in each namespace.
// Reading a namespace in forbidden is refused.
func clusterWith(forbidden string, namespaces ...string) *kubernetes.Client {
	objs := make([]runtime.Object, 0, len(namespaces))
	for _, ns := range namespaces {
		objs = append(objs, &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": inventory.APIVersionModuleInstance,
			"kind":       inventory.KindModuleInstance,
			"metadata":   map[string]any{"name": "web", "namespace": ns},
		}})
	}
	fake := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{inventory.ModuleInstanceGVR: "ModuleInstanceList"}, objs...)
	fake.PrependReactor("get", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetNamespace() == forbidden {
			return true, nil, apierrors.NewForbidden(inventory.ModuleInstanceGVR.GroupResource(), "web", errors.New("no"))
		}
		return false, nil, nil
	})
	return &kubernetes.Client{Resources: kubetest.Resources(), Dynamic: fake}
}

func TestRefuseSecondCopy(t *testing.T) {
	namespace := func(value string, source config.Source) *config.ResolvedKubernetesConfig {
		k := &config.ResolvedKubernetesConfig{}
		k.Namespace = config.ResolvedField{Value: value, Source: source}
		return k
	}
	fromConfig := namespace("team", config.SourceConfig)

	t.Run("a copy in default is refused with both ways out", func(t *testing.T) {
		err := refuseSecondCopy(context.Background(), clusterWith("", "default"), fromConfig, "web")
		var exitErr *opmexit.ExitError
		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, opmexit.ExitValidationError, exitErr.Code)
		assert.Contains(t, err.Error(), "-n default")
		assert.Contains(t, err.Error(), "-n team")
	})

	passes := []struct {
		name   string
		client *kubernetes.Client
		k      *config.ResolvedKubernetesConfig
	}{
		{"nothing recorded", clusterWith(""), fromConfig},
		{"recorded where it goes", clusterWith("", "default", "team"), fromConfig},
		{"the flag decides", clusterWith("", "default"), namespace("team", config.SourceFlag)},
		{"the environment decides", clusterWith("", "default"), namespace("team", config.SourceEnv)},
		{"the config names default", clusterWith("", "default"), namespace("default", config.SourceConfig)},
		{"default cannot be read", clusterWith("default", "default"), fromConfig},
	}
	for _, tc := range passes {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, refuseSecondCopy(context.Background(), tc.client, tc.k, "web"))
		})
	}
}
