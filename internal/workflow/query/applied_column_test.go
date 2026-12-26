package query

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/output"
)

// The time column of the list is the time since the last apply, and says so.
func TestInstanceList_AppliedColumn(t *testing.T) {
	out := captureStdout(t, func() {
		require.NoError(t, RenderInstanceListOutput([]InstanceSummary{{Name: "web", Age: "5m", Status: "Ready"}}, output.FormatTable, false))
	})
	assert.Contains(t, out, "APPLIED")
	assert.NotContains(t, out, "AGE")
}
