package instance

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/output"
)

// An empty result is an empty list for a script and a sentence for a reader.
func TestShowInstanceList_Empty(t *testing.T) {
	cases := map[output.Format]string{
		output.FormatJSON:  "[]",
		output.FormatYAML:  "[]",
		output.FormatTable: `No instances found in namespace "nothing-here"`,
		output.FormatWide:  `No instances found in namespace "nothing-here"`,
	}
	for format, want := range cases {
		client, _ := fakeClusterClient()
		out := captureOutput(t, func() {
			require.NoError(t, showInstanceList(context.Background(), client, nil, format, "nothing-here", false))
		})
		assert.Contains(t, out, want, string(format))
		if format == output.FormatJSON || format == output.FormatYAML {
			assert.NotContains(t, out, "No instances found", string(format))
		}
	}
}
