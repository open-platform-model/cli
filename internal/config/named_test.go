package config

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// A file named by --config or OPM_CONFIG must exist; only the default file
// may be absent.
func TestLoad_ANamedFileThatIsMissingIsRefused(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "prodd.cue")
	for name, run := range map[string]func() error{
		"--config": func() error {
			t.Setenv("OPM_CONFIG", "")
			return Load(&GlobalConfig{}, LoaderOptions{ConfigFlag: missing})
		},
		"OPM_CONFIG": func() error {
			t.Setenv("OPM_CONFIG", missing)
			return Load(&GlobalConfig{}, LoaderOptions{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := run()
			var exitErr *opmexit.ExitError
			require.True(t, errors.As(err, &exitErr), "%v", err)
			assert.Equal(t, opmexit.ExitNotFound, exitErr.Code)
			assert.Contains(t, exitErr.Err.Error(), name)
		})
	}

	t.Setenv("OPM_CONFIG", "")
	t.Setenv("HOME", t.TempDir())
	require.NoError(t, Load(&GlobalConfig{}, LoaderOptions{}))
}
