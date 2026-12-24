package cmdutil_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseManifestOutputFormat(t *testing.T) {
	format, err := cmdutil.ParseManifestOutputFormat("yaml")
	require.NoError(t, err)
	assert.Equal(t, output.FormatYAML, format)

	_, err = cmdutil.ParseManifestOutputFormat("table")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid output format")
}

// --out-dir alone is said to do nothing, and is not refused.
func TestWarnOutDirIgnored(t *testing.T) {
	for _, tc := range []struct {
		name  string
		args  []string
		split bool
		warns bool
	}{
		{"out-dir alone", []string{"--out-dir", "d"}, false, true},
		{"out-dir with split", []string{"--out-dir", "d"}, true, false},
		{"neither", nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			output.SetupLogging(output.LogConfig{})
			output.SetLogWriter(&logs)
			t.Cleanup(func() { output.SetupLogging(output.LogConfig{}) })
			c := &cobra.Command{}
			c.Flags().String("out-dir", "./manifests", "")
			require.NoError(t, c.ParseFlags(tc.args))

			cmdutil.WarnOutDirIgnored(c, tc.split)

			assert.Equal(t, tc.warns, strings.Contains(logs.String(), "--out-dir has no effect without --split"), logs.String())
		})
	}
}
