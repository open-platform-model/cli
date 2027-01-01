package controllercmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// The paths of the objects that uninstallServer holds.
const (
	recordPath     = "/apis/opmodel.dev/v1alpha1/namespaces/opm-system/moduleinstances/opm-controller"
	armedPath      = "/apis/opmodel.dev/v1alpha1/namespaces/apps/moduleinstances/web"
	deploymentPath = "/apis/apps/v1/namespaces/opm-system/deployments/opm-controller-manager"
	settingsPath   = "/api/v1/namespaces/opm-system/configmaps/settings"
	namespacePath  = "/api/v1/namespaces/opm-system"
)

// uninstallServer is a fake API server inside the test process that holds an
// installed controller: a Deployment, a ConfigMap, the Namespace and the
// record that lists them. It answers reads and deletes, and logs every write.
type uninstallServer struct {
	mu      sync.Mutex
	objects map[string]map[string]any
	writes  []string
}

func newUninstallServer() *uninstallServer {
	object := func(apiVersion, kind, namespace, name string) map[string]any {
		return map[string]any{"apiVersion": apiVersion, "kind": kind, "metadata": map[string]any{
			"name": name, "namespace": namespace, "uid": "uid-" + name, "resourceVersion": "1",
			"labels": map[string]any{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "uuid-1"},
		}}
	}
	record := object("opmodel.dev/v1alpha1", "ModuleInstance", "opm-system", "opm-controller")
	record["spec"] = map[string]any{"owner": inventory.OwnerCLI}
	record["status"] = map[string]any{"instanceUUID": "uuid-1", "inventory": map[string]any{"revision": 1, "count": 3, "entries": []any{
		map[string]any{"group": "apps", "kind": "Deployment", "namespace": "opm-system", "name": "opm-controller-manager", "v": "v1"},
		map[string]any{"group": "", "kind": "ConfigMap", "namespace": "opm-system", "name": "settings", "v": "v1"},
		map[string]any{"group": "", "kind": "Namespace", "namespace": "", "name": "opm-system", "v": "v1"},
	}}}
	return &uninstallServer{objects: map[string]map[string]any{
		recordPath:     record,
		deploymentPath: object("apps/v1", "Deployment", "opm-system", "opm-controller-manager"),
		settingsPath:   object("v1", "ConfigMap", "opm-system", "settings"),
		namespacePath:  object("v1", "Namespace", "", "opm-system"),
	}}
}

// mark sets opmodel.dev/keep=true on the object at path.
func (s *uninstallServer) mark(path string) {
	s.objects[path]["metadata"].(map[string]any)["annotations"] = map[string]any{opmlabels.AnnotationKeep: "true"}
}

// arm adds an instance that carries the controller's cleanup finalizer.
func (s *uninstallServer) arm() {
	s.objects[armedPath] = map[string]any{"apiVersion": "opmodel.dev/v1alpha1", "kind": "ModuleInstance", "metadata": map[string]any{
		"name": "web", "namespace": "apps", "uid": "uid-web", "resourceVersion": "1", "finalizers": []any{inventory.CleanupFinalizer},
	}}
}

func (s *uninstallServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	answer := func(code int, body any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(body)
	}
	served := func(groupVersion string, resources ...any) {
		answer(http.StatusOK, map[string]any{"kind": "APIResourceList", "apiVersion": "v1", "groupVersion": groupVersion, "resources": resources})
	}
	resource := func(name, kind string, namespaced bool) any {
		return map[string]any{"name": name, "kind": kind, "namespaced": namespaced, "verbs": []any{"get", "list", "delete"}}
	}
	if r.Method != http.MethodGet {
		s.writes = append(s.writes, r.Method+" "+r.URL.Path)
	}
	switch r.URL.Path {
	case "/api/v1":
		served("v1", resource("configmaps", "ConfigMap", true), resource("namespaces", "Namespace", false))
		return
	case "/apis/apps/v1":
		served("apps/v1", resource("deployments", "Deployment", true))
		return
	case "/apis/opmodel.dev/v1alpha1/moduleinstances":
		items := []any{}
		for _, path := range []string{recordPath, armedPath} {
			if obj, ok := s.objects[path]; ok {
				items = append(items, obj)
			}
		}
		answer(http.StatusOK, map[string]any{"kind": "ModuleInstanceList", "apiVersion": "opmodel.dev/v1alpha1", "metadata": map[string]any{}, "items": items})
		return
	}
	obj, ok := s.objects[r.URL.Path]
	switch {
	case !ok:
		answer(http.StatusNotFound, map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Failure", "reason": "NotFound", "code": 404})
	case r.Method == http.MethodDelete:
		delete(s.objects, r.URL.Path)
		answer(http.StatusOK, map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Success"})
	default:
		answer(http.StatusOK, obj)
	}
}

// uninstall runs "opm controller uninstall" with args against the server, and
// returns everything it printed.
func (s *uninstallServer) uninstall(t *testing.T, args ...string) (string, error) {
	t.Helper()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	kubeconfig := filepath.Join(t.TempDir(), "kubeconfig")
	require.NoError(t, os.WriteFile(kubeconfig, []byte(`apiVersion: v1
kind: Config
current-context: t
clusters: [{name: t, cluster: {server: "`+srv.URL+`"}}]
contexts: [{name: t, context: {cluster: t, user: t}}]
users: [{name: t, user: {}}]
`), 0o600))
	for _, name := range []string{"OPM_KUBECONFIG", "OPM_CONTEXT"} {
		t.Setenv(name, "")
	}
	t.Setenv("KUBECONFIG", os.DevNull)
	kubernetes.ResetClient()
	t.Cleanup(kubernetes.ResetClient)

	cmd := NewControllerUninstallCmd(&config.GlobalConfig{})
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetArgs(append([]string{"--kubeconfig", kubeconfig, "--context", "t"}, args...))

	r, w, err := os.Pipe()
	require.NoError(t, err)
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w
	output.SetLogWriter(w)
	runErr := cmd.Execute()
	os.Stdout, os.Stderr = stdout, stderr
	output.SetLogWriter(stderr)
	require.NoError(t, w.Close())
	out, err := io.ReadAll(r)
	require.NoError(t, err)
	return string(out), runErr
}

// The closing line counts a marked object as kept, apart from the number left
// behind, and the object has its own line. Without a mark the closing line is
// as before.
func TestControllerUninstall_ClosingLineCountsKeptObjects(t *testing.T) {
	s := newUninstallServer()
	s.mark(settingsPath)

	out, err := s.uninstall(t)

	require.NoError(t, err, out)
	assert.Contains(t, s.objects, settingsPath, "the marked ConfigMap still exists")
	assert.Equal(t, []string{"DELETE " + deploymentPath, "DELETE " + recordPath}, s.writes)
	assert.Contains(t, out, "(1 resource(s) deleted, 1 left behind, 1 kept)")
	var kept string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "ConfigMap/opm-system/settings") {
			kept += line
		}
	}
	assert.Contains(t, kept, "= kept")
	assert.NotContains(t, kept, "left behind")

	s = newUninstallServer()

	out, err = s.uninstall(t)

	require.NoError(t, err, out)
	assert.Contains(t, out, "(2 resource(s) deleted, 1 left behind)")
	assert.NotContains(t, out, "kept")
}

// A marked controller Deployment stops --remove-finalizers with exit code 2
// before anything is written.
func TestControllerUninstall_MarkedDeploymentStopsRemoveFinalizers(t *testing.T) {
	s := newUninstallServer()
	s.arm()
	s.mark(deploymentPath)

	out, err := s.uninstall(t, "--remove-finalizers", "--timeout", "1s")

	var exitErr *opmexit.ExitError
	require.ErrorAs(t, err, &exitErr, out)
	assert.Equal(t, opmexit.ExitValidationError, exitErr.Code)
	assert.Contains(t, err.Error(), opmlabels.AnnotationKeep)
	assert.Contains(t, err.Error(), "no ModuleInstance was changed")
	assert.Empty(t, s.writes)
}
