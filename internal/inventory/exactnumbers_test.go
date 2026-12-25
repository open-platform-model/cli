package inventory

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Whole numbers above 2^53 are recorded as they are.
func TestJSONNormalizeMap_KeepsWholeNumbersExact(t *testing.T) {
	out, err := jsonNormalizeMap(map[string]any{"id": int64(1234567890123456789), "list": []any{int(3)}, "half": 0.5})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"id": int64(1234567890123456789), "list": []any{int64(3)}, "half": 0.5}, out)
}
