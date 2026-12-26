package scaffold

import (
	"os"
	"path/filepath"
	"testing"

	"cuelang.org/go/mod/modfile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cueedit"
)

// The template trees of the repo are what the official table names: the major
// the shortcut resolves, built on catalog 5 alone.
func TestOfficialTemplatesInTheTree(t *testing.T) {
	for _, tpl := range Official {
		name := filepath.Join("..", "..", "templates", tpl.Name, "cue.mod", "module.cue")
		data, err := os.ReadFile(name)
		require.NoError(t, err)
		f, err := modfile.Parse(data, name)
		require.NoError(t, err)

		declared, err := cueedit.ReadCueModModule(filepath.Dir(filepath.Dir(name)))
		require.NoError(t, err)
		assert.Equal(t, Segment+"/"+tpl.Name+"@"+tpl.DefaultMajor, declared)

		assert.Contains(t, f.Deps, config.Catalog5Path, tpl.Name)
		assert.NotContains(t, f.Deps, config.DefaultCatalogPath, tpl.Name)
	}
}
