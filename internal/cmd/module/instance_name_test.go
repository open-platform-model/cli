package modulecmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// writeNamedModule writes a module named web_app that lists no core
// dependency. A render of it logs the synthetic instance name and then fails
// at synthesis, so it needs no registry and never contacts a cluster.
func writeNamedModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "cue.mod"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "cue.mod", "module.cue"),
		[]byte("module: \"example.com/modules/web_app@v0\"\nlanguage: version: \"v0.17.0\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "module.cue"), []byte(`package web_app

kind: "Module"
metadata: {name: "web_app", modulePath: "example.com/modules/web_app@v0", version: "0.1.0"}
#config: {}
debugValues: {}
`), 0o644))
	return dir
}

// writeDeadKubeconfig writes a kubeconfig whose server refuses connections,
// so apply can build its client without a cluster.
func writeDeadKubeconfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kubeconfig")
	require.NoError(t, os.WriteFile(path, []byte(`apiVersion: v1
kind: Config
current-context: dead
clusters:
  - name: dead
    cluster:
      server: https://127.0.0.1:1
contexts:
  - name: dead
    context:
      cluster: dead
      user: dead
users:
  - name: dead
    user: {}
`), 0o600))
	return path
}

// namingCommands are the module commands that deploy or print a synthetic
// instance, each with the arguments it needs to reach the render offline.
var namingCommands = []struct {
	name string
	new  func(*config.GlobalConfig) *cobra.Command
	args func(t *testing.T) []string
}{
	{"build", NewModuleBuildCmd, func(*testing.T) []string { return nil }},
	{"apply", NewModuleApplyCmd, func(t *testing.T) []string {
		return []string{"--kubeconfig", writeDeadKubeconfig(t)}
	}},
}

func TestModuleBuildAndApply_InstanceName(t *testing.T) {
	cases := []struct {
		name  string
		flags []string
		want  string
	}{
		{"--name", []string{"--name", "foo"}, "foo"},
		{"--instance-name", []string{"--instance-name", "foo"}, "foo"},
		{"neither", nil, "web-app-debug"},
	}
	for _, c := range namingCommands {
		for _, tc := range cases {
			t.Run(c.name+" "+tc.name, func(t *testing.T) {
				cuemodtest.NoRegistry(t)
				kubernetes.ResetClient()
				t.Cleanup(kubernetes.ResetClient)
				logs := captureLogs(t)

				cmd := c.new(&config.GlobalConfig{})
				cmd.SetOut(&bytes.Buffer{})
				cmd.SetErr(&bytes.Buffer{})
				cmd.SetArgs(append(append([]string{writeNamedModule(t)}, c.args(t)...), tc.flags...))

				require.Error(t, cmd.Execute(), "the fixture stops at synthesis")
				assert.Contains(t, logs.String(), `Building synthetic instance "`+tc.want+`"`)
			})
		}
	}
}

func TestModuleBuildAndApply_NameAndInstanceNameTogetherIsAUsageError(t *testing.T) {
	for _, c := range namingCommands {
		t.Run(c.name, func(t *testing.T) {
			cmd := c.new(&config.GlobalConfig{})
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetErr(&bytes.Buffer{})
			cmd.SetArgs([]string{filepath.Join(t.TempDir(), "absent"), "--name", "a", "--instance-name", "b"})

			err := cmd.Execute()

			require.Error(t, err)
			assert.Contains(t, err.Error(), "[instance-name name] were all set")
			var exitErr *opmexit.ExitError
			assert.False(t, errors.As(err, &exitErr), "a usage error exits 1 through main's non-ExitError path")
		})
	}
}

func TestModuleBuildAndApply_InstanceNameIsADeprecatedAlias(t *testing.T) {
	for _, c := range namingCommands {
		t.Run(c.name, func(t *testing.T) {
			cmd := c.new(&config.GlobalConfig{})

			old := cmd.Flags().Lookup("instance-name")
			require.NotNil(t, old, "the old spelling still parses")
			assert.Equal(t, "use --name", old.Deprecated)
			assert.True(t, old.Hidden, "a deprecated flag is not in the help")

			var warnings bytes.Buffer
			cmd.SetOut(&warnings)
			require.NoError(t, cmd.ParseFlags([]string{"--instance-name", "web"}))
			assert.Equal(t, "Flag --instance-name has been deprecated, use --name\n", warnings.String())
		})
	}
}
