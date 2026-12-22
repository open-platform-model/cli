package catalogcmd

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

// With no registry configured anywhere, registry check names the missing
// configuration instead of calling the build unpublished.
func TestCatalogRegistryCheck_NoRegistryConfigured(t *testing.T) {
	cuemodtest.NoRegistry(t)
	cmd := NewCatalogRegistryCheckCmd(&config.GlobalConfig{ConfigPath: filepath.Join(t.TempDir(), "config.cue")})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"opmodel.dev/catalogs/opm@v4.4.4"})

	err := cmd.Execute()

	var exitErr *opmexit.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, opmexit.ExitValidationError, exitErr.Code, "%v", err)
	assert.Contains(t, err.Error(), "no registry is configured")
	assert.Contains(t, err.Error(), "opm config init")
	assert.NotContains(t, err.Error(), "not published")
}
