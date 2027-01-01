package modulecmd

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/module"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// The command itself warns in a suspended namespace. The cluster is a server
// of this test with a controller-owned instance "web" in "team", and the
// render is stood in for, which would need a registry.
func TestRunModuleApply_WarnsInASuspendedNamespace(t *testing.T) {
	var writes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes = append(writes, r.Method+" "+r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/api/v1/namespaces/team"):
			_, _ = w.Write([]byte(`{"apiVersion":"v1","kind":"Namespace","metadata":{"name":"team","annotations":{"` + opmlabels.AnnotationSuspend + `":"true"}}}`))
		case strings.HasSuffix(r.URL.Path, "/namespaces/team/moduleinstances/web"):
			_, _ = w.Write([]byte(`{"apiVersion":"` + inventory.APIVersionModuleInstance + `","kind":"ModuleInstance","metadata":{"name":"web","namespace":"team"},"spec":{"owner":"controller"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"apiVersion":"v1","kind":"Status","status":"Failure","reason":"NotFound","code":404}`))
		}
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
		return &render.Result{
			Instance: module.InstanceMetadata{Name: "web", Namespace: "team", UUID: "uuid-web"},
			Module:   module.ModuleMetadata{ModulePath: "testing.opmodel.dev/modules/cli/podinfo@v0", Name: "podinfo", Version: "0.1.4"},
			Resources: []*unstructured.Unstructured{{Object: map[string]any{
				"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]any{"name": "c", "namespace": "team"},
			}}},
		}, nil
	}
	t.Setenv("OPM_NAMESPACE", "")
	kubernetes.ResetClient()
	t.Cleanup(kubernetes.ResetClient)
	var logs bytes.Buffer
	output.SetLogWriter(&logs)
	t.Cleanup(func() { output.SetLogWriter(os.Stderr) })
	cfg := &config.GlobalConfig{}
	cfg.Kubernetes.Namespace = "team"

	err := runModuleApply([]string{t.TempDir()}, cfg, &cmdutil.RenderFlags{}, &cmdutil.K8sFlags{Kubeconfig: kubeconfig}, applyOpts{dryRun: true})

	require.NoError(t, err, logs.String())
	assert.Regexp(t, `WARN[^\n]*opmodel\.dev/suspend[^\n]*\bteam\b|WARN[^\n]*\bteam\b[^\n]*opmodel\.dev/suspend`, logs.String())
	assert.Empty(t, writes)
}

func TestModuleApplyHelp_NamesTheAnnotations(t *testing.T) {
	long := NewModuleApplyCmd(&config.GlobalConfig{}).Long
	assert.Contains(t, long, opmlabels.AnnotationSuspend)
	assert.Contains(t, long, opmlabels.AnnotationPrune)
}
