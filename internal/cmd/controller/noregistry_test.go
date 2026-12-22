package controllercmd

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// With no registry configured anywhere, install names the missing
// configuration before any cluster call, and never says what the catalog or
// the controller module has published.
func TestRunControllerInstall_NoRegistryConfigured(t *testing.T) {
	for name, flags := range map[string]installFlags{
		"seeding the Platform":  {},
		"catalog prerelease":    {catalogPrerelease: true},
		"without a Platform":    {skipPlatform: true},
		"floating module major": {skipPlatform: true, version: "v1"},
	} {
		t.Run(name, func(t *testing.T) {
			cuemodtest.NoRegistry(t)
			logs := captureLogs(t)
			configPath := filepath.Join(t.TempDir(), "config.cue")

			err := runControllerInstall(context.Background(), &config.GlobalConfig{ConfigPath: configPath}, &cmdutil.K8sFlags{
				Kubeconfig: filepath.Join(t.TempDir(), "nonexistent-kubeconfig"),
			}, flags)

			var exitErr *opmexit.ExitError
			require.ErrorAs(t, err, &exitErr)
			assert.Equal(t, opmexit.ExitValidationError, exitErr.Code, "%v", err)
			assert.False(t, exitErr.Printed)
			assert.Contains(t, err.Error(), "no registry is configured")
			assert.Contains(t, err.Error(), "OPM_REGISTRY")
			assert.Contains(t, err.Error(), "opm config init")
			for _, text := range []string{err.Error(), logs.String()} {
				assert.NotContains(t, text, "published")
				assert.NotContains(t, text, "kubeconfig")
			}
		})
	}
}
