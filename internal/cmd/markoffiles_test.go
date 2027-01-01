package cmd

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

// markFile is a file of the instance that marks the Deployment and the Service
// of the app.
const markFile = `package instance

components: podinfo: metadata: annotations: "opmodel.dev/keep": "true"
`

// The whole command ends with 2, says how to mark the objects, and leaves the
// instance as it is.
func TestApply_RefusesAMarkOfTheFiles(t *testing.T) {
	for name, args := range map[string][]string{"apply": nil, "dry run": {"--dry-run"}, "forced": {"--force"}} {
		t.Run(name, func(t *testing.T) {
			c := newFilesCluster(t, inventory.OwnerController, map[string]string{"mark.cue": markFile})
			before := c.spec()

			code, printed, said := c.run(append([]string{"instance", "apply", c.dir, "--timeout", "1s"}, args...)...)

			assert.Equal(t, opmexit.ExitValidationError, code, said)
			assert.Empty(t, c.writes)
			assert.Equal(t, before, c.spec())
			assert.NotContains(t, printed, "would set spec.module")
			for _, command := range []string{
				"kubectl annotate deployments.apps shop-podinfo -n shop opmodel.dev/keep=true",
				"kubectl annotate services shop-podinfo -n shop opmodel.dev/keep=true",
			} {
				assert.Regexp(t, `(?m)`+regexp.QuoteMeta(command)+`\s*$`, said)
			}
		})
	}
}

// A diff changes nothing, so it refuses nothing: it lists the mark as it lists
// every field of the files.
func TestDiff_AMarkOfTheFiles(t *testing.T) {
	c := newFilesCluster(t, inventory.OwnerController, map[string]string{"extra.cue": limitFile, "mark.cue": markFile})

	code, printed, said := c.diff()

	assert.Equal(t, 0, code, said)
	_, list, found := strings.Cut(printed, willNotApply)
	require.True(t, found, printed)
	assert.Regexp(t, `Deployment/shop-podinfo\s+`+regexp.QuoteMeta(keepPath)+`\n`, list)
	assert.Regexp(t, `Service/shop-podinfo\s+`+regexp.QuoteMeta(keepPath)+`\n`, list)
	assert.Less(t, strings.LastIndex(list, keepPath), strings.Index(list, frontMemory), "the marks come first: %s", list)
	assert.NotContains(t, printed+said, "kubectl annotate")
}
