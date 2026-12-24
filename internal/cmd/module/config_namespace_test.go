package modulecmd

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	"github.com/open-platform-model/cli/internal/output"
)

// module build renders into the namespace of the flag, else the environment,
// else the config file, else "default". The fixture stops at synthesis, after
// the debug line that names the namespace.
func TestModuleBuild_Namespace(t *testing.T) {
	cases := []struct {
		name, env, conf, want string
		args                  []string
	}{
		{name: "flag", env: "envns", conf: "cfgns", args: []string{"-n", "flagns"}, want: "flagns"},
		{name: "env", env: "envns", conf: "cfgns", want: "envns"},
		{name: "config", conf: "cfgns", want: "cfgns"},
		{name: "default", want: "default"},
	}
	for _, c := range []func(*config.GlobalConfig) *cobra.Command{NewModuleBuildCmd} {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cuemodtest.NoRegistry(t)
				t.Setenv("OPM_NAMESPACE", tc.env)
				logs := captureLogs(t)
				output.SetupLogging(output.LogConfig{Verbose: true})
				output.SetLogWriter(logs)

				cfg := &config.GlobalConfig{}
				cfg.Kubernetes.Namespace = tc.conf
				cmd := c(cfg)
				cmd.SetOut(&bytes.Buffer{})
				cmd.SetErr(&bytes.Buffer{})
				cmd.SetArgs(append([]string{writeNamedModule(t)}, tc.args...))

				require.Error(t, cmd.Execute(), "the fixture stops at synthesis")
				assert.Regexp(t, `synthesizing the instance.*namespace=`+tc.want, logs.String())
			})
		}
	}
}
