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
