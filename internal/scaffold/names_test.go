package scaffold

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cueedit"
)

func TestValidateNewModulePath_RefusesNamesThatCannotWork(t *testing.T) {
	cases := []struct{ path, reason string }{
		{"example.com/modules/if@v0", "CUE keyword"},
		{"example.com/modules/for@v0", "CUE keyword"},
		{"example.com/modules/true@v0", "CUE keyword"},
		{"example.com/modules/null@v0", "CUE keyword"},
		{"example.com/modules/identity@v0", `"identity"`},
		{"example.com/modules/" + strings.Repeat("l", 64) + "@v0", "63 characters"},
		{"example.com/x@v01", "leading zero"},
	}
	for _, c := range cases {
		err := ValidateNewModulePath(c.path)
		require.Error(t, err, c.path)
		assert.Contains(t, err.Error(), c.reason, c.path)
	}
	for _, path := range []string{
		"example.com/modules/iffy@v0",
		"example.com/modules/" + strings.Repeat("l", 63) + "@v0",
		"example.com/x@v10",
	} {
		assert.NoError(t, ValidateNewModulePath(path), path)
	}
}

func TestInitialVersionOf_FollowsThePathMajor(t *testing.T) {
	assert.Equal(t, "0.1.0", initialVersionOf("example.com/x@v0"))
	assert.Equal(t, "2.0.0", initialVersionOf("example.com/x@v2"))
	assert.Equal(t, "12.0.0", initialVersionOf("example.com/x@v12"))
}

// The scaffold states a version of its major, so its identity passes vet.
func TestReidentify_MajorAboveZero(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.CopyFS(dir, os.DirFS("../../templates/minimal")))

	require.NoError(t, Reidentify(dir, "opmodel.dev/templates/minimal@v1", "example.com/modules/renamed@v2"))

	version, _, err := cueedit.ReadIdentityVersion(dir)
	require.NoError(t, err)
	assert.Equal(t, "2.0.0", version)
}
