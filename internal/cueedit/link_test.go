package cueedit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A linked file is edited where it really is, and stays a link.
func TestSetCueModModule_WritesBehindALink(t *testing.T) {
	behind := filepath.Join(t.TempDir(), "module.cue")
	require.NoError(t, os.WriteFile(behind, []byte("module: \"example.com/a@v0\"\n"), 0o640))
	require.NoError(t, os.Chmod(behind, 0o640))
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "cue.mod"), 0o750))
	link := filepath.Join(dir, "cue.mod", "module.cue")
	require.NoError(t, os.Symlink(behind, link))

	_, err := SetCueModModule(dir, "example.com/b@v0")
	require.NoError(t, err)

	got, err := os.Readlink(link)
	require.NoError(t, err, "the link stays a link")
	assert.Equal(t, behind, got)
	data, err := os.ReadFile(behind)
	require.NoError(t, err)
	assert.Contains(t, string(data), "example.com/b@v0")
	info, err := os.Stat(behind)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
}
