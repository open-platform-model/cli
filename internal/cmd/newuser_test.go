package cmd

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What a new user reads in an empty folder: the folder, what is missing and
// the command that makes it, in words that need no knowledge of the tool.
func TestCommandsInAFolderThatIsNoModule(t *testing.T) {
	for _, tc := range []struct {
		args []string
		says string
	}{
		{[]string{"module", "build"}, "is not a module: no cue.mod/module.cue"},
		{[]string{"module", "eval"}, "is not a module: no cue.mod/module.cue"},
		{[]string{"module", "version", "set", "1.0.0"}, "is not a module: it has no identity/identity.cue"},
		{[]string{"instance", "build", "."}, "holds no instance package: no cue.mod/module.cue"},
		{[]string{"catalog", "registry", "check", "foo"}, "write <path>@<version>, for example"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("OPM_CONFIG", "")
			t.Setenv("KUBECONFIG", os.DevNull)
			t.Chdir(t.TempDir())

			said, err := os.CreateTemp(t.TempDir(), "said")
			require.NoError(t, err)
			stdout, stderr := os.Stdout, os.Stderr
			os.Stdout, os.Stderr = said, said
			var direct bytes.Buffer
			Run(tc.args, &direct)
			os.Stdout, os.Stderr = stdout, stderr
			require.NoError(t, said.Close())
			data, err := os.ReadFile(said.Name())
			require.NoError(t, err)
			out := string(data) + direct.String()

			assert.Contains(t, out, tc.says)
			assert.NotContains(t, out, "matched no packages")
			assert.NotContains(t, out, "#IdentityPackage")
		})
	}
}
