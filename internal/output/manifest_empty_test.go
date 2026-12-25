package output

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A render of nothing is an empty list, not an empty output.
func TestWriteManifests_Empty(t *testing.T) {
	for _, format := range []Format{FormatJSON, FormatYAML} {
		var buf bytes.Buffer
		require.NoError(t, WriteManifests(nil, ManifestOptions{Format: format, Writer: &buf}))
		assert.Equal(t, "[]\n", buf.String(), string(format))
	}
}
