package render

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/library/opm/kernel"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/output"
)

const overrideHint = "values files add to values.cue and cannot override it"

func TestFromInstanceFile_SaysThatValuesFilesCannotOverride(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
		return path
	}
	write("pkg/cue.mod/module.cue", "module: \"instance.local/web@v0\"\nlanguage: version: \"v0.17.0\"\n")
	instanceFile := write("pkg/instance.cue", "package instance\n\nkind: \"ModuleInstance\"\nmetadata: {name: \"web\", namespace: \"demo\"}\n#module: #config: {replicas: int, other?: int}\nvalues: _\n")
	write("pkg/values.cue", "package instance\n\nvalues: replicas: 3\n")
	conflicting := write("prod.cue", "values: replicas: 1\n")
	broken := write("bad.cue", "values: other: 1 & 2\n")

	run := func(valuesFile string) string {
		var logs bytes.Buffer
		output.SetupLogging(output.LogConfig{})
		output.SetLogWriter(&logs)
		t.Cleanup(func() { output.SetupLogging(output.LogConfig{}) })
		_, err := FromInstanceFile(context.Background(), InstanceFileOpts{
			InstanceFilePath: instanceFile,
			ValuesFiles:      []string{valuesFile},
			K8sConfig:        &config.ResolvedKubernetesConfig{},
			Config:           &config.GlobalConfig{},
		})
		require.Error(t, err)
		return logs.String()
	}

	assert.Contains(t, run(conflicting), overrideHint)
	assert.NotContains(t, run(broken), overrideHint)
}

// The library attributes a conflict of a real instance package to the -f file
// itself.
func TestOverridesPackageValues_AttributedToTheValuesFile(t *testing.T) {
	dir := t.TempDir()
	prod := filepath.Join(t.TempDir(), "prod.cue")
	ctx := cuecontext.New()
	own := ctx.CompileString("replicas: 3", cue.Filename(filepath.Join(dir, "values.cue")))
	file := ctx.CompileString("replicas: 1", cue.Filename(prod))
	err := own.Unify(file).Validate()
	require.Error(t, err)

	assert.True(t, overridesPackageValues(err, dir, []kernel.Source{{Origin: prod}}))
	assert.False(t, overridesPackageValues(err, dir, nil))
}
