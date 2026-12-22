package instance

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// With no registry configured anywhere, instance init names the missing
// configuration instead of what the module has published.
func TestInstanceInit_NoRegistryConfigured(t *testing.T) {
	cuemodtest.NoRegistry(t)
	cmd := NewInstanceInitCmd(&config.GlobalConfig{ConfigPath: filepath.Join(t.TempDir(), "config.cue")})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"web", "opmodel.dev/modules/web_app", "--namespace", "apps", "--dir", filepath.Join(t.TempDir(), "web")})

	err := cmd.Execute()

	var exitErr *opmexit.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, opmexit.ExitValidationError, exitErr.Code, "%v", err)
	assert.False(t, exitErr.Printed)
	assert.Contains(t, err.Error(), "no registry is configured")
	assert.Contains(t, err.Error(), "opm config init")
	assert.NotContains(t, err.Error(), "published version")
}
