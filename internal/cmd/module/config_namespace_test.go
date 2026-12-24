package modulecmd

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// module build, vet and apply render into the namespace of the flag, else the environment,
// else the config file, else "default". The fixture stops at synthesis, after
// the debug line that names the namespace.
func TestModuleCommands_Namespace(t *testing.T) {
	cases := []struct {
		name, env, conf, want string
		args                  []string
	}{
		{name: "flag", env: "envns", conf: "cfgns", args: []string{"-n", "flagns"}, want: "flagns"},
		{name: "env", env: "envns", conf: "cfgns", want: "envns"},
		{name: "config", conf: "cfgns", want: "cfgns"},
		{name: "default", want: "default"},
	}
	commands := []struct {
		name string
		run  func(t *testing.T, cfg *config.GlobalConfig, args []string) error
	}{
		{"build", func(t *testing.T, cfg *config.GlobalConfig, args []string) error {
			return execute(NewModuleBuildCmd(cfg), append([]string{writeNamedModule(t)}, args...))
		}},
		// vet's render step, which its earlier checks reach with a registry.
		{"vet", func(t *testing.T, cfg *config.GlobalConfig, args []string) error {
			rf := &cmdutil.RenderFlags{}
			if len(args) > 0 {
				rf.Namespace = args[1]
			}
			return renderVetModule(t.Context(), cfg, writeNamedModule(t), rf, output.InstanceLogger("web"))
		}},
		{"apply", func(t *testing.T, cfg *config.GlobalConfig, args []string) error {
			return execute(NewModuleApplyCmd(cfg), append([]string{writeNamedModule(t), "--kubeconfig", writeDeadKubeconfig(t)}, args...))
		}},
	}
	for _, c := range commands {
		for _, tc := range cases {
			t.Run(c.name+" "+tc.name, func(t *testing.T) {
				cuemodtest.NoRegistry(t)
				t.Setenv("OPM_NAMESPACE", tc.env)
				logs := captureLogs(t)
				output.SetupLogging(output.LogConfig{Verbose: true})
				output.SetLogWriter(logs)

				kubernetes.ResetClient()
				t.Cleanup(kubernetes.ResetClient)

				cfg := &config.GlobalConfig{}
				cfg.Kubernetes.Namespace = tc.conf

				require.Error(t, c.run(t, cfg, tc.args), "the fixture stops at synthesis")
				assert.Regexp(t, `synthesizing the instance.*namespace=`+tc.want, logs.String())
			})
		}
	}
}

// execute runs a command with args, quietly.
func execute(cmd *cobra.Command, args []string) error {
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs(args)
	return cmd.Execute()
}
