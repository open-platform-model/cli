package fsatomic

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolve_TakesDotDotAfterALink(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "deep", "er"), 0o750))
	require.NoError(t, os.Symlink(filepath.Join("deep", "er"), filepath.Join(root, "short")))
	require.NoError(t, os.Symlink("short/../target", filepath.Join(root, "link")))

	got, err := Resolve(filepath.Join(root, "link"))
	require.NoError(t, err)

	want, err := filepath.EvalSymlinks(filepath.Join(root, "deep"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(want, "target"), got)
}

func TestResolve_RefusesALoop(t *testing.T) {
	link := filepath.Join(t.TempDir(), "loop")
	require.NoError(t, os.Symlink(link, link))

	_, err := Resolve(link)
	assert.Error(t, err)
}

func TestWriteFile_KeepsTheModeAndReplacesALink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	require.NoError(t, os.WriteFile(path, []byte("old"), 0o600))
	require.NoError(t, os.Chmod(path, 0o640))

	require.NoError(t, WriteFile(path, []byte("new"), 0o644))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o640), info.Mode().Perm())

	link := filepath.Join(dir, "l")
	require.NoError(t, os.Symlink(path, link))
	require.NoError(t, WriteFile(link, []byte("other"), 0o644))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "new", string(data), "the link is not followed")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 2, "no temporary file stays")
}

func TestCreateNew_RefusesADanglingLink(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "l")
	require.NoError(t, os.Symlink(filepath.Join(dir, "absent"), link))

	assert.ErrorIs(t, CreateNew(link, []byte("x"), 0o600), fs.ErrExist)
	assert.NoFileExists(t, filepath.Join(dir, "absent"))
}
