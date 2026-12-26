package e2e

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A module of catalog 5 on a platform that has catalog 4 only is refused with
// one hint that names the missing catalog.
func TestE2E_ModBuildAndVet_NameTheMissingCatalogMajor(t *testing.T) {
	platformDir, err := filepath.Abs(filepath.Join("..", "..", "hack", "platform"))
	require.NoError(t, err)
	home := seedRenderHome(t)
	for _, verb := range []string{"build", "vet"} {
		t.Run(verb, func(t *testing.T) {
			stdout, stderr, err := runOPMWithEnv(t, t.TempDir(), home, 120*time.Second,
				"module", verb, repoTemplateDir(t, "standard"), "--platform", platformDir)
			require.Error(t, err, stdout)
			out := stdout + stderr
			assert.Contains(t, out, "the platform has no opmodel.dev/catalogs/opm@v5, which this module depends on")
			assert.Equal(t, 1, strings.Count(out, "Hint:"), out)
		})
	}
}
