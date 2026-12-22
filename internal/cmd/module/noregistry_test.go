package modulecmd

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// With no registry configured anywhere, a command that looks a published
// module or template up names the missing configuration.
func TestModule_NoRegistryConfigured(t *testing.T) {
	for _, tc := range []struct {
		name string
		cmd  func(*config.GlobalConfig) *cobra.Command
		args func(dir string) []string
	}{
		{"build of a published module", NewModuleBuildCmd, func(string) []string {
			return []string{"opmodel.dev/modules/web_app"}
		}},
		{"init from the default template", NewModuleInitCmd, func(dir string) []string {
			return []string{"example.com/modules/my_app@v0", "--dir", dir}
		}},
		{"init from an exact template", NewModuleInitCmd, func(dir string) []string {
			return []string{"example.com/modules/my_app@v0", "--template", "opmodel.dev/modules/web_app@1.0.0", "--dir", dir}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cuemodtest.NoRegistry(t)
			configPath := filepath.Join(t.TempDir(), "config.cue")
			cmd := tc.cmd(&config.GlobalConfig{ConfigPath: configPath})
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetErr(&bytes.Buffer{})
			cmd.SetArgs(tc.args(filepath.Join(t.TempDir(), "my_app")))

			err := cmd.Execute()

			var exitErr *opmexit.ExitError
			require.ErrorAs(t, err, &exitErr)
			assert.Equal(t, opmexit.ExitValidationError, exitErr.Code, "%v", err)
			assert.False(t, exitErr.Printed)
			assert.Contains(t, err.Error(), "no registry is configured")
			assert.Contains(t, err.Error(), "opm config init")
			assert.NotContains(t, err.Error(), "published version")
		})
	}
}
