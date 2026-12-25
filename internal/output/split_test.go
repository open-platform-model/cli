package output

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func splitObject(apiVersion, kind, namespace, name string, labels map[string]any) *unstructured.Unstructured {
	meta := map[string]any{"name": name, "namespace": namespace}
	if labels != nil {
		meta["labels"] = labels
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind, "metadata": meta,
	}}
}

func opmLabels() map[string]any {
	return map[string]any{"app.kubernetes.io/managed-by": "opm-cli", "module-instance.opmodel.dev/name": "web"}
}

func TestWriteSplitManifests_ReplacesItsOwnFiles(t *testing.T) {
	for _, format := range []Format{FormatYAML, FormatJSON} {
		t.Run(string(format), func(t *testing.T) {
			opts := SplitOptions{OutDir: t.TempDir(), Format: format}
			first := []*unstructured.Unstructured{splitObject("apps/v1", "Deployment", "a", "web", opmLabels())}
			require.NoError(t, WriteSplitManifests(first, opts))

			// Another namespace, API version and managed-by value of OPM.
			labels := opmLabels()
			labels["app.kubernetes.io/managed-by"] = "opm-controller"
			second := []*unstructured.Unstructured{splitObject("apps/v2", "Deployment", "b", "web", labels)}
			require.NoError(t, WriteSplitManifests(second, opts))

			data, err := os.ReadFile(filepath.Join(opts.OutDir, "deployment-web."+string(format)))
			require.NoError(t, err)
			assert.Contains(t, string(data), "apps/v2")
		})
	}
}

// A module may state its own managed-by on a raw object, and a catalog of
// someone else may set no label at all: a second build still works.
func TestWriteSplitManifests_SecondBuildOfUnlabeledObjects(t *testing.T) {
	helm := map[string]any{"app.kubernetes.io/managed-by": "Helm", "module-instance.opmodel.dev/name": "web"}
	opts := SplitOptions{OutDir: t.TempDir(), Format: FormatYAML}
	own := splitObject("v1", "ConfigMap", "a", "own", helm)
	bare := splitObject("v1", "ConfigMap", "a", "bare", nil)
	require.NoError(t, WriteSplitManifests([]*unstructured.Unstructured{own, bare}, opts))

	changed := splitObject("v1", "ConfigMap", "a", "own", helm)
	changed.Object["data"] = map[string]any{"k": "v"}
	require.NoError(t, WriteSplitManifests([]*unstructured.Unstructured{changed, bare}, opts))
}

func TestWriteSplitManifests_RefusesForeignFiles(t *testing.T) {
	object := splitObject("apps/v1", "Deployment", "a", "web", opmLabels())
	const head = "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n"
	const managed = "  labels:\n    app.kubernetes.io/managed-by: opm-cli\n"
	tests := map[string]string{
		"not a manifest":   "my notes\n",
		"empty":            "",
		"no label":         head,
		"managed by Helm":  head + "  labels:\n    app.kubernetes.io/managed-by: Helm\n",
		"another name":     "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: db\n" + managed,
		"another kind":     "apiVersion: apps/v1\nkind: StatefulSet\nmetadata:\n  name: web\n" + managed,
		"another group":    "apiVersion: example.com/v1\nkind: Deployment\nmetadata:\n  name: web\n" + managed,
		"two objects":      head + managed + "---\n" + head + managed,
		"a second, broken": head + managed + "---\n{\n",
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "deployment-web.yaml")
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
			other := splitObject("v1", "Service", "a", "web", opmLabels())

			err := WriteSplitManifests([]*unstructured.Unstructured{other, object}, SplitOptions{OutDir: dir, Format: FormatYAML})
			require.Error(t, err)
			assert.Contains(t, err.Error(), path)
			data, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.Equal(t, content, string(data))
			assert.NoFileExists(t, filepath.Join(dir, "service-web.yaml"), "nothing is written")
		})
	}
}

func TestWriteSplitManifests_NeverFollowsALink(t *testing.T) {
	object := splitObject("v1", "Service", "a", "web", opmLabels())
	other := t.TempDir()
	require.NoError(t, WriteSplitManifests([]*unstructured.Unstructured{object}, SplitOptions{OutDir: other, Format: FormatYAML}))
	for name, target := range map[string]string{
		"to an own file": filepath.Join(other, "service-web.yaml"),
		"dangling":       filepath.Join(other, "absent"),
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "service-web.yaml")
			require.NoError(t, os.Symlink(target, path))

			err := WriteSplitManifests([]*unstructured.Unstructured{object}, SplitOptions{OutDir: dir, Format: FormatYAML})
			require.Error(t, err)
			assert.Contains(t, err.Error(), path)
			got, linkErr := os.Readlink(path)
			require.NoError(t, linkErr)
			assert.Equal(t, target, got)
			assert.NoFileExists(t, filepath.Join(other, "absent"))
		})
	}
}
