package findings

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue/cuecontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	liberrors "github.com/open-platform-model/library/opm/errors"
)

// The findings the library leaves out are counted.
func TestExplainedError_SaysHowManyMoreThereAre(t *testing.T) {
	var src strings.Builder
	for i := range liberrors.MaxFindings + 5 {
		fmt.Fprintf(&src, "f%d: 1\nf%d: 2\n", i, i)
	}
	err := cuecontext.New().CompileString(src.String()).Validate()
	require.Error(t, err)

	e := New("render failed", err, nil)

	assert.Equal(t, fmt.Sprintf("render failed: %d issues", liberrors.MaxFindings+5), e.Headline())
	assert.True(t, strings.HasSuffix(e.Block(), "\n\nand 5 more"), e.Block())
}

// A sentence that names a file below the working directory names it from there.
func TestInDirectory(t *testing.T) {
	wd, err := os.Getwd()
	require.NoError(t, err)

	got := inDirectory(wd, `values file "`+filepath.Join(wd, "p.yaml")+`": no good`)

	assert.Equal(t, `values file "p.yaml": no good`, got)
}

// Only the names of the user's file are left out, and only for a value.
func TestWithoutName(t *testing.T) {
	for _, tc := range []struct {
		path, message string
		kept          bool
	}{
		{"values.password.value", `reference "HUNTER2" not found`, false},
		{"values", "undefined field: HUNTER2", false},
		{"debugValues.password", `reference "HUNTER2" not found`, false},
		{"#config.password", `reference "image" not found`, true},
		{"components.web", `reference "image" not found`, true},
		{"values.replicas", `got string "three", want int`, true},
	} {
		f := liberrors.Finding{Path: tc.path, Message: tc.message}

		withoutName(&f)

		if tc.kept {
			assert.Equal(t, tc.message, f.Message, tc.path)
			continue
		}
		assert.Equal(t, unquoted, f.Message, tc.path)
	}
}
