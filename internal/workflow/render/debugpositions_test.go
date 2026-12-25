package render

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	liberrors "github.com/open-platform-model/library/opm/errors"
	"github.com/open-platform-model/library/opm/kernel"

	"github.com/open-platform-model/cli/internal/cmdutil/cmdutiltest"
)

// A finding about debugValues points only at a file inside the module's own
// directory, and a published module has none: a field the module does not
// write out is declared by core, in the CUE cache.
func TestDebugValuesRelocate_StaysInTheModule(t *testing.T) {
	registry := cmdutiltest.SecretRegistry(t)
	k := kernel.New(kernel.WithRegistry(registry))
	dir := cmdutiltest.WriteSecretModule(t)
	local, err := k.AcquireModuleFromDir(context.Background(), dir)
	require.NoError(t, err)
	published, err := k.AcquireModuleFromRegistry(context.Background(), "example.com/modules/e@v0", "v0.1.0")
	require.NoError(t, err)

	const origin = "somewhere/debugValues"
	positions := func(relocate func(*liberrors.Finding), path string) []liberrors.Position {
		f := liberrors.Finding{Path: path, Positions: []liberrors.Position{{File: origin, Line: 1, Column: 1}}}
		relocate(&f)
		return f.Positions
	}

	inModule := positions(DebugValuesRelocate(local, origin, dir), "values.replicas")
	require.Len(t, inModule, 1)
	assert.Equal(t, filepath.Join(dir, "module.cue"), inModule[0].File)

	for _, path := range []string{"values.replicas", "values.nosuch"} {
		assert.Empty(t, positions(DebugValuesRelocate(published, origin, ""), path), path)
		assert.Empty(t, positions(DebugValuesRelocate(published, origin, t.TempDir()), path), path)
	}
}
