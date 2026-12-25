package apply

import (
	"context"
	"testing"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
)

// A finished task the cluster cleaned up is not created again while the render
// is the one the record shows as applied.
func TestWithoutFinishedTasks(t *testing.T) {
	captureLog(t)
	job := migrationJob("v1", nil)
	job.Object["spec"].(map[string]any)["ttlSecondsAfterFinished"] = int64(100)
	rec := &inventory.Record{
		LastAppliedRenderDigest: "sha256:a",
		Inventory:               inventory.Inventory{Entries: []k8sinventory.Entry{k8sinventory.NewEntry(job)}},
	}
	run := func(rec *inventory.Record, digest string) int {
		cluster := newApplyCluster()
		kept, _ := WithoutFinishedTasks(context.Background(), cluster.client, []*unstructured.Unstructured{job}, rec, digest, output.InstanceLogger("demo"))
		return len(kept)
	}

	assert.Equal(t, 0, run(rec, "sha256:a"))
	assert.Equal(t, 1, run(rec, "sha256:b"), "a changed render runs the task")
	assert.Equal(t, 1, run(&inventory.Record{Inventory: rec.Inventory}, "sha256:a"), "an unfinished apply proves nothing")
	assert.Equal(t, 1, run(nil, "sha256:a"))
	assert.Equal(t, []string{"default/migrate"}, expiringJobs(&workflowrender.Result{Resources: []*unstructured.Unstructured{job}}))
}
