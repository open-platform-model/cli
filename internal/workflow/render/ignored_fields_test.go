package render

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/library/opm/kernel"

	"github.com/open-platform-model/cli/internal/output"
)

// A field beside `values` that nothing uses is a warning that names the file
// and the field; a helper that the values refer to is not.
func TestWarnIgnoredFields(t *testing.T) {
	cases := []struct{ name, content, want string }{
		{"unused field", "values: {replicas: 3}\nreplica: 4\n", "replica beside `values` has no effect"},
		{"used helper", "tag: \"1.0\"\nvalues: image: tag\n", ""},
		{"no values field", "replicas: 3\n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			output.SetupLogging(output.LogConfig{})
			output.SetLogWriter(&logs)
			t.Cleanup(func() { output.SetLogWriter(os.Stderr) })

			file := filepath.Join(t.TempDir(), "prod.cue")
			require.NoError(t, os.WriteFile(file, []byte(tc.content), 0o600))
			k := kernel.New()
			sources, err := loadValuesSources(k, []string{file})
			require.NoError(t, err)
			WarnIgnoredFields(k, sources...)

			if tc.want == "" {
				assert.Empty(t, logs.String())
				return
			}
			assert.Contains(t, logs.String(), "prod.cue")
			assert.Contains(t, logs.String(), tc.want)
		})
	}
}
