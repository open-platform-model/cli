package controllercmd

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cmdutil/cmdutiltest"
	"github.com/open-platform-model/cli/internal/config"
	ctrllib "github.com/open-platform-model/cli/internal/controller"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	"github.com/open-platform-model/cli/internal/modref"
)

// A refused value of an install is named in the file and on the line that set
// it, or as a recorded value, and a secret is not printed.
func TestModuleRenderer_FindingsPointAtWhatSetTheValue(t *testing.T) {
	cuemodtest.ColdCache(t)
	registry := cmdutiltest.SecretRegistry(t)
	res := &modref.Resolution{Path: cmdutiltest.ProbeModulePath, Major: "v0", Version: "v0.1.0"}
	cfg := &config.GlobalConfig{Registry: registry, ConfigPath: filepath.Join(t.TempDir(), "config.cue")}
	render := moduleRenderer(cfg, &config.ResolvedKubernetesConfig{})
	dir := t.TempDir()
	t.Chdir(dir)
	write := func(name, content string) string {
		require.NoError(t, os.WriteFile(name, []byte(content), 0o600))
		return name
	}
	good := map[string]any{"host": "a", "password": map[string]any{"value": "s"}}

	printed := func(recorded map[string]any, files ...string) string {
		values, err := ctrllib.MergeValues(ctrllib.ValuesInput{Recorded: recorded, Files: files, Registry: registry})
		require.NoError(t, err)
		r, w, err := os.Pipe()
		require.NoError(t, err)
		read := make(chan string)
		go func() {
			data, _ := io.ReadAll(r)
			read <- string(data)
		}()
		stdout, stderr := os.Stdout, os.Stderr
		os.Stdout, os.Stderr = w, w
		_, err = render(context.Background(), res, values.Source, values.Relocate)
		os.Stdout, os.Stderr = stdout, stderr
		require.NoError(t, w.Close())
		require.Error(t, err)
		return <-read
	}

	said := printed(good, write("a.yaml", "replicas: 2\n"), write("b.yaml", "# later\nreplicas: three\n"))
	assert.Contains(t, said, `values.replicas: got string "three", want int`)
	assert.Contains(t, said, "> b.yaml:2:", "the last file that sets the field")
	assert.NotContains(t, said, "a.yaml")

	said = printed(good, write("c.cue", "values: {\n\treplicas: 50\n}\n"))
	assert.Contains(t, said, "> c.cue:2:")

	said = printed(good, write("d.json", "{\n  \"mode\": \"live\"\n}\n"))
	assert.Contains(t, said, "> d.json:2:")

	said = printed(map[string]any{"host": "a", "password": map[string]any{"value": "s"}, "replicas": 50})
	assert.Contains(t, said, "values.replicas: 50 is out of bounds")
	assert.Contains(t, said, "> values recorded on opm-system/opm-controller")

	said = printed(good, write("e.yaml", "password: HUNTER2marker\n"))
	assert.Contains(t, said, "values.password")
	assert.Contains(t, said, "> e.yaml:1:")
	assert.NotContains(t, said, "HUNTER2marker")
}
