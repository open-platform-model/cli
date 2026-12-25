package dockercfg

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A linked credential file, as a dotfiles tool makes one, is written where it
// really is and stays a link; a dangling link gets its target.
func TestUpsert_WritesBehindALink(t *testing.T) {
	for _, state := range []string{"existing", "dangling", "dangling into a missing folder", "relative"} {
		t.Run(state, func(t *testing.T) {
			root := t.TempDir()
			behind := filepath.Join(root, "store", "config.json")
			if state != "dangling into a missing folder" {
				require.NoError(t, os.Mkdir(filepath.Dir(behind), 0o700))
			}
			if state == "existing" || state == "relative" {
				require.NoError(t, os.WriteFile(behind, []byte(`{"credsStore":"x"}`), 0o640))
				require.NoError(t, os.Chmod(behind, 0o640))
			}
			target := behind
			if state == "relative" {
				target = filepath.Join("store", "config.json")
			}
			link := filepath.Join(root, "config.json")
			require.NoError(t, os.Symlink(target, link))

			require.NoError(t, Upsert(link, "example.com", "u", "s"))

			got, err := os.Readlink(link)
			require.NoError(t, err, "the link stays a link")
			assert.Equal(t, target, got)
			data, err := os.ReadFile(behind)
			require.NoError(t, err)
			assert.Contains(t, string(data), "example.com")
			if state == "existing" {
				info, err := os.Stat(behind)
				require.NoError(t, err)
				assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
			}
		})
	}
}
