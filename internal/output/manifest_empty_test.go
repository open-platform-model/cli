package output

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A render of nothing is an empty array in JSON, and nothing in the YAML
// stream, so that the stream stays readable between others.
func TestWriteManifests_Empty(t *testing.T) {
	for format, want := range map[Format]string{FormatJSON: "[]\n", FormatYAML: ""} {
		var buf bytes.Buffer
		require.NoError(t, WriteManifests(nil, ManifestOptions{Format: format, Writer: &buf}))
		assert.Equal(t, want, buf.String(), string(format))
	}
}
