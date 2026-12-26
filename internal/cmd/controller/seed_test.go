package controllercmd

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/controller/controllertest"
	"github.com/open-platform-model/cli/internal/platform"
)

// The seed follows the controller that install deploys: an older one does not
// get catalog 5.
func TestResolveBeforeCluster_SeedFollowsTheController(t *testing.T) {
	entries := []platform.Entry{
		{Path: config.DefaultCatalogPath, Version: "4.11.0", Enable: true},
		{Path: config.Catalog5Path, Version: "5.0.0", Enable: true},
	}
	old := resolveCatalogSeed
	t.Cleanup(func() { resolveCatalogSeed = old })
	resolveCatalogSeed = func(context.Context, string, bool) (platform.Seed, error) {
		return platform.Seed{Entries: entries}, nil
	}
	reg := controllertest.Registry(t,
		controllertest.Version{Module: "1.4.0", Controller: "1.4.0"},
		controllertest.Version{Module: "1.5.0", Controller: "1.5.0"},
	)

	for version, want := range map[string]int{"1.4.0": 1, "1.5.0": 2} {
		seed, _, _, err := resolveBeforeCluster(context.Background(), &config.GlobalConfig{Registry: reg}, installFlags{version: version})
		require.NoError(t, err, version)
		assert.Equal(t, entries[:want], seed.Entries, version)
	}
}
