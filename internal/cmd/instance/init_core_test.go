package instance

import (
	"testing"

	"cuelang.org/go/mod/modfile"
	"cuelang.org/go/mod/module"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/modref"
)

// parseModFile parses a module file from its deps lines.
func parseModFile(t *testing.T, deps string) *modfile.File {
	t.Helper()
	text := "module: \"example.com/modules/web_app@v1\"\nlanguage: version: \"v0.17.0\"\n" + deps
	mf, err := modfile.Parse([]byte(text), "module.cue")
	require.NoError(t, err)
	return mf
}

func webAppVersion(t *testing.T) module.Version {
	t.Helper()
	mv, err := module.NewVersion("example.com/modules/web_app@v1", "v1.0.6")
	require.NoError(t, err)
	return mv
}

const coreV1AndV2 = `deps: "opmodel.dev/core@v1": v: "v1.2.0"
deps: "opmodel.dev/core@v2": v: "v2.0.0-beta.4"
`

func TestCorePinOf_ReleaseListsTheCLIMajorAndAnother(t *testing.T) {
	mf := parseModFile(t, coreV1AndV2)

	t.Run("CLI on core v1", func(t *testing.T) {
		got, err := corePinOf(mf, webAppVersion(t), "v1")
		require.NoError(t, err)
		assert.Equal(t, "opmodel.dev/core@v1", got.Path())
		assert.Equal(t, "v1.2.0", got.Version())
	})
	t.Run("CLI on core v2", func(t *testing.T) {
		got, err := corePinOf(mf, webAppVersion(t), "v2")
		require.NoError(t, err)
		assert.Equal(t, "opmodel.dev/core@v2", got.Path())
		assert.Equal(t, "v2.0.0-beta.4", got.Version())
	})
}

func TestCorePinOf_NeitherMajorIsTheCLIs(t *testing.T) {
	mf := parseModFile(t, `deps: "opmodel.dev/core@v3": v: "v3.1.0"
deps: "opmodel.dev/core@v2": v: "v2.0.0"
`)
	got, err := corePinOf(mf, webAppVersion(t), "v1")
	require.NoError(t, err)
	assert.Equal(t, "opmodel.dev/core@v3", got.Path())
	assert.Equal(t, "v3.1.0", got.Version())
}

func TestCorePinOf_OneCoreMajorKeepsItsCore(t *testing.T) {
	mf := parseModFile(t, `deps: "opmodel.dev/core@v2": v: "v2.0.0-beta.4"
`)
	got, err := corePinOf(mf, webAppVersion(t), "v1")
	require.NoError(t, err)
	assert.Equal(t, "opmodel.dev/core@v2", got.Path())
	assert.Equal(t, "v2.0.0-beta.4", got.Version())
}

func TestCorePinOf_NoCoreIsRefused(t *testing.T) {
	mf := parseModFile(t, `deps: "opmodel.dev/catalogs/opm@v4": v: "v4.8.0"
`)
	got, err := corePinOf(mf, webAppVersion(t), "v1")
	assert.Equal(t, module.Version{}, got)
	var refusal *modref.RefusalError
	require.ErrorAs(t, err, &refusal)
	assert.Equal(t, "example.com/modules/web_app@v1.0.6 declares no opmodel.dev/core dependency", refusal.Refusal.Headline)
	assert.Equal(t, "Choose a release of an OPM module; every one depends on core.", refusal.Refusal.Action)
}
