package modulecmd

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/library/opm/module"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/workflow/render"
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
		map[schema.GroupVersionResource]string{inventory.ModuleInstanceGVR: "ModuleInstanceList", inventory.ModulePackageGVR: "ModulePackageList"}, objs...)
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

	t.Run("a failed read of the target still looks in default", func(t *testing.T) {
		err := refuseSecondCopy(context.Background(), clusterWith("team", "default"), fromConfig, "web")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "-n default")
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
		{"the target cannot be read and default holds nothing", clusterWith("team"), fromConfig},
	}
	for _, tc := range passes {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, refuseSecondCopy(context.Background(), tc.client, tc.k, "web"))
		})
	}
}

// apply itself asks the guard, before it writes anything. The cluster is a
// server of this test that records an instance "web" in "default" only, and
// the render is stood in for, which would need a registry.
func TestRunModuleApply_RefusesASecondCopy(t *testing.T) {
	var writes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes = append(writes, r.Method+" "+r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/namespaces/default/moduleinstances/web") {
			_, _ = w.Write([]byte(`{"apiVersion":"` + inventory.APIVersionModuleInstance + `","kind":"ModuleInstance","metadata":{"name":"web","namespace":"default"}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"apiVersion":"v1","kind":"Status","status":"Failure","reason":"NotFound","code":404}`))
	}))
	t.Cleanup(server.Close)
	kubeconfig := filepath.Join(t.TempDir(), "kubeconfig")
	require.NoError(t, os.WriteFile(kubeconfig, []byte(`apiVersion: v1
kind: Config
current-context: fake
clusters: [{name: fake, cluster: {server: "`+server.URL+`"}}]
contexts: [{name: fake, context: {cluster: fake, user: fake}}]
users: [{name: fake, user: {}}]
`), 0o600))

	rendered := renderModule
	t.Cleanup(func() { renderModule = rendered })
	renderModule = func(context.Context, render.ModuleOpts) (*render.Result, error) {
		return &render.Result{Instance: module.InstanceMetadata{Name: "web", Namespace: "team"}}, nil
	}
	t.Setenv("OPM_NAMESPACE", "")
	kubernetes.ResetClient()
	t.Cleanup(kubernetes.ResetClient)
	cfg := &config.GlobalConfig{}
	cfg.Kubernetes.Namespace = "team"

	err := runModuleApply([]string{t.TempDir()}, cfg, &cmdutil.RenderFlags{}, &cmdutil.K8sFlags{Kubeconfig: kubeconfig}, applyOpts{})

	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.Contains(t, err.Error(), "second copy")
	assert.Empty(t, writes)
}
