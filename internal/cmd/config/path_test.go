package config_test

import (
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
