package instance

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/output"
)

// diff diffs an empty render against the instance.
func (c *club) diff(t *testing.T) string {
	t.Helper()
	return captureOutput(t, func() {
		require.NoError(t, executeInstanceDiff(context.Background(), c.client, nil, "guestbook", "club", "uuid-1",
			output.InstanceLogger("guestbook")))
	})
}

// What the diff says of a marked object of a controller-managed instance
// depends on the version of the controller. What is not marked, or belongs to
// another instance, is worded without the mark.
func TestDiff_NamesTheMarkByTheVersionOfTheController(t *testing.T) {
	for name, tc := range map[string]struct{ version, want string }{
		"knows the mark": {"1.7.0", "kept: marked with opmodel.dev/keep"},
		"is older":       {"1.6.0", "the controller removes it: controller 1.6.0 does not know the mark opmodel.dev/keep"},
		"cannot be read": {"", "marked with opmodel.dev/keep: controller 1.7.0 and later keep it, an older controller removes it"},
	} {
		t.Run(name, func(t *testing.T) {
			theirs := clubObject("v1", "Secret", "club", "theirs", "true")
			theirs.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByController, opmlabels.ModuleInstanceUUID: "uuid-other"})
			objects := []*unstructured.Unstructured{
				clubObject("v1", "Secret", "club", "login", "true"), clubObject("v1", "Secret", "club", "old", ""),
				clubObject("v1", claimKind, "club", "photos", "true"), theirs,
			}

			out := newClub(t, objects...).managedByController(t, tc.version, true, "Delete").diff(t)

			assert.Contains(t, out, "Secret/login (club) [orphaned - "+tc.want+"]")
			assert.Contains(t, out, claimKind+"/photos (club) [orphaned - "+tc.want+"]")
			assert.Contains(t, out, "Secret/old (club) [orphaned - the controller removes it: spec.prune of the instance is set]")
			assert.NotContains(t, lineWith(out, "Secret/theirs"), "opmodel.dev/keep")
		})
	}
}

// Without spec.dataPolicy Delete an older controller keeps a marked claim as
// it keeps every claim, and without spec.prune it keeps everything.
func TestDiff_AnOlderControllerKeepsWhatItsSpecKeeps(t *testing.T) {
	claim := clubObject("v1", claimKind, "club", "photos", "true")

	out := newClub(t, claim).managedByController(t, "1.6.0", true, "").diff(t)
	assert.Contains(t, out, claimKind+"/photos (club) [orphaned - kept: spec.dataPolicy of the instance is not Delete]")

	out = newClub(t, claim).managedByController(t, "1.6.0", false, "Delete").diff(t)
	assert.Contains(t, out, claimKind+"/photos (club) [orphaned - kept: spec.prune of the instance is false]")
}
