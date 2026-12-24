package config_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cmd"
	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// homeWithMarkedConfig sets HOME to a temp directory that holds a default
// config file with a marker, and returns that file.
func homeWithMarkedConfig(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("OPM_CONFIG", "")
	path := filepath.Join(home, ".opm", "config.cue")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte("config: {}\n// MINE\n"), 0o600))
	return path
}

func TestConfigInit_WritesTheNamedFile(t *testing.T) {
	for _, via := range []string{"flag", "env"} {
		t.Run(via, func(t *testing.T) {
			defaultPath := homeWithMarkedConfig(t)
			named := filepath.Join(t.TempDir(), "other", "c.cue")
			args := []string{"config", "init", "--force"}
			if via == "flag" {
				args = append(args, "--config", named)
			} else {
				t.Setenv("OPM_CONFIG", named)
			}

			require.Zero(t, cmd.Run(args, io.Discard))

			assert.FileExists(t, named)
			data, err := os.ReadFile(defaultPath)
			require.NoError(t, err)
			assert.Contains(t, string(data), "MINE", "the default file is untouched")
		})
	}
}

func TestConfigVet_ChecksTheNamedFile(t *testing.T) {
	homeWithMarkedConfig(t)
	bad := filepath.Join(t.TempDir(), "bad.cue")
	require.NoError(t, os.WriteFile(bad, []byte("config: skewPolicy: \"nope\"\n"), 0o600))

	assert.Equal(t, opmexit.ExitValidationError, cmd.Run([]string{"config", "vet", "--config", bad}, io.Discard))
	assert.Equal(t, opmexit.ExitNotFound, cmd.Run([]string{"config", "vet", "--config", bad + ".absent"}, io.Discard))

	t.Setenv("OPM_CONFIG", bad)
	assert.Equal(t, opmexit.ExitValidationError, cmd.Run([]string{"config", "vet"}, io.Discard))
}

// A platform.cue beside a named config file is the user's own file: init
// keeps it and vet does not judge it.
func TestConfig_LegacyPlatformFileOnlyBesideTheDefault(t *testing.T) {
	homeWithMarkedConfig(t)
	dir := t.TempDir()
	platform := filepath.Join(dir, "platform.cue")
	require.NoError(t, os.WriteFile(platform, []byte("package platform\n"), 0o600))
	named := filepath.Join(dir, "config.cue")

	require.Zero(t, cmd.Run([]string{"config", "init", "--config", named}, io.Discard))
	assert.FileExists(t, platform)
	assert.Zero(t, cmd.Run([]string{"config", "vet", "--config", named}, io.Discard))
}

func TestConfig_HintsRepeatTheConfigFlag(t *testing.T) {
	homeWithMarkedConfig(t)
	named := filepath.Join(t.TempDir(), "c.cue")

	var stderr bytes.Buffer
	cmd.Run([]string{"config", "vet", "--config", named}, &stderr)
	assert.Contains(t, stderr.String(), "opm config init --config "+named)

	require.NoError(t, os.WriteFile(named, []byte("config: {}\n"), 0o600))
	stderr.Reset()
	cmd.Run([]string{"config", "init", "--config", named}, &stderr)
	assert.Contains(t, stderr.String(), "opm config init --config "+named+" --force")

	require.NoError(t, os.WriteFile(named, []byte("not cue {{{\n"), 0o600))
	stderr.Reset()
	cmd.Run([]string{"config", "vet", "--config", named}, &stderr)
	assert.Contains(t, stderr.String(), "opm config vet --config "+named)
}

func TestConfigInit_ExpandsATildeTheShellLeft(t *testing.T) {
	defaultPath := homeWithMarkedConfig(t)
	home := filepath.Dir(filepath.Dir(defaultPath))
	t.Chdir(t.TempDir())
	t.Setenv("OPM_CONFIG", "~/x.cue")

	require.Zero(t, cmd.Run([]string{"config", "init"}, io.Discard))

	assert.FileExists(t, filepath.Join(home, "x.cue"))
	assert.NoDirExists(t, "~")
}
