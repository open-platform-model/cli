package render

import (
	"testing"

	"cuelang.org/go/cue/cuecontext"
	"github.com/open-platform-model/library/opm/k8s/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeUnifiedValues(t *testing.T) {
	ctx := cuecontext.New()

	values, err := decodeUnifiedValues(ctx.CompileString(`d: id: 1234567890123456789`))
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"d": map[string]any{"id": int64(1234567890123456789)}}, values)

	values, err = decodeUnifiedValues(ctx.CompileString(`d: id: 18446744073709551616`))
	var tooLarge *object.NumberRangeError
	require.ErrorAs(t, err, &tooLarge)
	assert.Equal(t, "values.d.id", tooLarge.Field)
	assert.Nil(t, values)
}
