package instance

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/output"
)

// The diff names the mark of a stale object that its mark keeps, a claim among
// them, with and without --delete-data. What is not marked, and what belongs
// to another instance, is worded as before.
func TestDiff_NamesTheMark(t *testing.T) {
	for _, deleteData := range []bool{false, true} {
		t.Run(fmt.Sprintf("deleteData=%v", deleteData), func(t *testing.T) {
			theirs := clubObject("v1", "Secret", "club", "theirs", "true")
			theirs.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "uuid-other"})
			c := newClub(t,
				clubObject("v1", "Secret", "club", "login", "true"),
				clubObject("v1", "Secret", "club", "old", "false"),
				clubObject("v1", "PersistentVolumeClaim", "club", "photos", "true"),
				clubObject("v1", "PersistentVolumeClaim", "club", "cache", ""),
				theirs,
			)

			out := captureOutput(t, func() {
				require.NoError(t, executeInstanceDiff(context.Background(), c.client, nil, "guestbook", "club", "uuid-1",
					output.InstanceLogger("guestbook"), removalFlags{DeleteData: deleteData}))
			})

			const marked = " (club) [orphaned - kept: marked with opmodel.dev/keep]"
			assert.Contains(t, out, "Secret/login"+marked)
			assert.Contains(t, out, "PersistentVolumeClaim/photos"+marked)
			assert.Contains(t, out, "Secret/old (club) [orphaned - will be removed on next apply]")
			assert.Contains(t, out, "Secret/theirs (club) [orphaned - left behind:")
			cache := "PersistentVolumeClaim/cache (club) [orphaned - kept: pass --delete-data to remove it and its data]"
			if deleteData {
				cache = "PersistentVolumeClaim/cache (club) [orphaned - will be removed on next apply]"
			}
			assert.Contains(t, out, cache)
		})
	}
}
