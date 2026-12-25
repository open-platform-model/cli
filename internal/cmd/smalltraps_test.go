package cmd

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"cuelabs.dev/go/oci/ociregistry/ocimem"
	"cuelang.org/go/mod/modregistrytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
)

// printed runs the CLI against registry and returns its exit code and
// everything it printed.
func printed(t *testing.T, registry string, args ...string) (code int, out string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	t.Setenv("OPM_CONFIG", "")
	t.Setenv("OPM_REGISTRY", registry)
	t.Setenv("CUE_REGISTRY", "")
	t.Setenv("KUBECONFIG", os.DevNull)

	said, err := os.CreateTemp(t.TempDir(), "said")
	require.NoError(t, err)
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = said, said
	code = func() int {
		defer func() { os.Stdout, os.Stderr = stdout, stderr }()
		return Run(args, io.MultiWriter(said))
	}()
	require.NoError(t, said.Close())
	data, err := os.ReadFile(said.Name())
	require.NoError(t, err)
	return code, string(data)
}

func writeTree(t *testing.T, content map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range content {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	}
	return dir
}

// publishRegistry is a registry that holds a reduced core schema and accepts a
// push of example.com modules.
func publishRegistry(t *testing.T) string {
	t.Helper()
	core, err := modregistrytest.New(fstest.MapFS{
		"opmodel.dev_core_v1.2.0/cue.mod/module.cue": {Data: []byte("module: \"opmodel.dev/core@v1\"\nlanguage: version: \"v0.17.0\"\n")},
		"opmodel.dev_core_v1.2.0/core.cue":           {Data: []byte("package core\n\n#IdentityPackage: {...}\n")},
	}, "")
	require.NoError(t, err)
	t.Cleanup(core.Close)
	store, err := modregistrytest.NewServer(ocimem.NewWithConfig(&ocimem.Config{ImmutableTags: true}), nil)
	require.NoError(t, err)
	t.Cleanup(store.Close)
	return "example.com=" + store.Host() + "+insecure," + core.Host() + "+insecure"
}

// The dry run says that it pushed nothing, and the hint after a version that
// is already published names the directory it was given.
func TestPublishOutput(t *testing.T) {
	cuemodtest.ColdCache(t)
	registry := publishRegistry(t)
	dir := writeTree(t, map[string]string{
		"cue.mod/module.cue":    "module: \"example.com/modules/demo@v0\"\nlanguage: version: \"v0.17.0\"\nsource: kind: \"self\"\n",
		"identity/identity.cue": "package identity\n\nModulePath: \"example.com/modules/demo@v0\"\nVersion: \"0.1.0\"\n",
		"module.cue": "package demo\n\nkind: \"Module\"\n" +
			"metadata: {name: \"demo\", modulePath: \"example.com/modules/demo@v0\", version: \"0.1.0\"}\n",
	})

	code, out := printed(t, registry, "module", "publish", dir, "--dry-run")
	require.Equal(t, 0, code, out)
	assert.Contains(t, out, "GO (dry run)")
	assert.NotContains(t, out, "pushing")

	code, out = printed(t, registry, "module", "publish", dir)
	require.Equal(t, 0, code, out)

	_, out = printed(t, registry, "module", "publish", dir)
	assert.Contains(t, out, "opm module version set 0.1.1 "+dir)
}

// Both build commands say that --out-dir alone does nothing.
func TestBuildCommandsWarnOfAnIgnoredOutDir(t *testing.T) {
	for _, group := range []string{"module", "instance"} {
		t.Run(group, func(t *testing.T) {
			_, out := printed(t, "", group, "build", filepath.Join(t.TempDir(), "nothere"), "--out-dir", "d")

			assert.Contains(t, out, "--out-dir has no effect without --split")
		})
	}
}

// The hint in an empty folder is plain text, not a block in a log field.
func TestInstanceInAnEmptyFolderPrintsPlainText(t *testing.T) {
	for _, command := range []string{"vet", "build"} {
		t.Run(command, func(t *testing.T) {
			dir := t.TempDir()

			code, out := printed(t, "", "instance", command, dir)

			assert.Equal(t, 2, code, out)
			assert.Contains(t, out, "\n  Create one:  opm instance init")
			assert.NotContains(t, out, "error=")
		})
	}
}
