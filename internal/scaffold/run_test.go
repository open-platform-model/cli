package scaffold

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"cuelang.org/go/mod/modregistrytest"
	"github.com/open-platform-model/library/opm/kernel"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
)

// templateRegistry serves two templates: "good" derives its metadata from its
// identity package, "literal" does not, so scaffolding it fails after the
// files are copied.
func templateRegistry(t *testing.T) string {
	t.Helper()
	files := fstest.MapFS{}
	for name, metadata := range map[string]string{
		"good":    "modulePath: id.ModulePath, version: id.Version",
		"literal": `modulePath: "example.com/templates/literal@v1", version: "1.0.0", other: id.ModulePath`,
	} {
		base := "example.com_templates_" + name + "_v1.0.0/"
		path := "example.com/templates/" + name
		files[base+"cue.mod/module.cue"] = &fstest.MapFile{Data: []byte(
			"module: \"" + path + "@v1\"\nlanguage: version: \"v0.17.0\"\n")}
		files[base+"identity/identity.cue"] = &fstest.MapFile{Data: []byte(
			"package identity\n\nModulePath: \"" + path + "@v1\"\nVersion: \"1.0.0\"\n")}
		files[base+"module.cue"] = &fstest.MapFile{Data: []byte(
			"package " + name + "\n\nimport id \"" + path + "/identity\"\n\nkind: \"Module\"\n" +
				"metadata: {name: \"" + name + "\", " + metadata + "}\n#config: {}\ndebugValues: {}\n")}
	}
	reg, err := modregistrytest.New(files, "")
	require.NoError(t, err)
	t.Cleanup(reg.Close)
	return reg.Host() + "+insecure"
}

func runTemplate(t *testing.T, template, dest string) error {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("OPM_CONFIG", "")
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	cuemodtest.ColdCache(t)
	registry := templateRegistry(t)
	ref, err := ParseTemplateRef("example.com/templates/" + template)
	require.NoError(t, err)
	_, err = Run(context.Background(), kernel.New(kernel.WithRegistry(registry)), registry, "example.com/modules/new@v1", ref, dest)
	return err
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestRun_LeavesOnlyTheNewFolder(t *testing.T) {
	parent := t.TempDir()
	dest := filepath.Join(parent, "a", "new")

	require.NoError(t, runTemplate(t, "good", dest))

	assert.Equal(t, []string{"new"}, names(t, filepath.Join(parent, "a")))
	assert.FileExists(t, filepath.Join(dest, "identity", "identity.cue"))
	info, err := os.Stat(dest)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), info.Mode().Perm())
}

func TestRun_FailureRemovesOnlyWhatItCreated(t *testing.T) {
	parent := t.TempDir()

	require.Error(t, runTemplate(t, "literal", filepath.Join(parent, "a", "b", "new")))

	assert.Empty(t, names(t, parent))
}

func TestRun_LeavesADestinationThatExists(t *testing.T) {
	for _, kind := range []string{"a dangling link", "a file", "an empty folder"} {
		t.Run(kind, func(t *testing.T) {
			parent := t.TempDir()
			dest := filepath.Join(parent, "new")
			switch kind {
			case "a dangling link":
				require.NoError(t, os.Symlink(filepath.Join(parent, "absent"), dest))
			case "a file":
				require.NoError(t, os.WriteFile(dest, []byte("mine"), 0o600))
			default:
				require.NoError(t, os.Mkdir(dest, 0o700))
			}

			err := runTemplate(t, "good", dest)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "already exists")
			_, statErr := os.Lstat(dest)
			require.NoError(t, statErr)
			assert.Equal(t, []string{"new"}, names(t, parent))
		})
	}
}
