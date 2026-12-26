package apply

import (
	"context"
	"slices"
	"testing"
	"time"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// recordingTasks gives the cluster's ModuleInstance CRD status.tasks, and its
// record the entry of job.
func recordingTasks(t *testing.T, cluster *applyCluster, job *unstructured.Unstructured) {
	t.Helper()
	crd := makeModuleInstanceCRD(true, true)
	versions := crd.Object["spec"].(map[string]any)["versions"].([]any)
	status := versions[0].(map[string]any)["schema"].(map[string]any)["openAPIV3Schema"].(map[string]any)["properties"].(map[string]any)["status"].(map[string]any)
	status["properties"].(map[string]any)["tasks"] = map[string]any{"type": "array"}
	require.NoError(t, cluster.dyn.Tracker().Update(crdGVR, crd, ""))

	record := cliOwnedInstanceWith("demo", "default", map[string]any{
		"group": "batch", "kind": "Job", "namespace": "default", "name": "migrate", "v": "v1", "component": "app",
	})
	record.Object["status"].(map[string]any)["tasks"] = []any{
		map[string]any{"namespace": "default", "name": "migrate", "digest": taskDigest(job)},
	}
	require.NoError(t, cluster.dyn.Tracker().Update(inventory.ModuleInstanceGVR, record, "default"))
}

func writtenTasks(t *testing.T, cluster *applyCluster) []any {
	t.Helper()
	doc := cluster.writtenDocument(t, "status")
	require.NotNil(t, doc)
	tasks, _ := doc["status"].(map[string]any)["tasks"].([]any)
	return tasks
}

func TestTaskDigest_LeavesOutLabelsAndAnnotations(t *testing.T) {
	job := migrationJob("v1", nil)
	relabelled := job.DeepCopy()
	relabelled.SetLabels(map[string]string{"version": "2"})
	relabelled.SetAnnotations(map[string]string{"a": "b"})
	assert.Equal(t, taskDigest(job), taskDigest(relabelled))
	assert.NotEqual(t, taskDigest(job), taskDigest(migrationJob("v2", nil)))
}

// A policy that rewrote the Job at creation makes every later apply look like
// a change to the API server. The record says the task did not change, so it
// does not run again.
func TestExecute_AnUnchangedTaskTheClusterRefusesIsLeftAlone(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, dryRun := range map[string]bool{"apply": false, "dry run": true} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := jobCluster(t, migrationJob("mirrored/v2", finishedConditions))
			recordingTasks(t, cluster, migrationJob("v2", nil))

			require.NoError(t, Execute(context.Background(), jobRequest(cluster, Options{DryRun: dryRun, Timeout: time.Second})))

			assert.Empty(t, cluster.deletes())
			assert.NotEmpty(t, logLine(logBuf.String(), "Job/default/migrate", "unchanged"), logBuf.String())
			if !dryRun {
				assert.NotContains(t, cluster.stored(), "patch jobs migrate")
				assert.Len(t, writtenTasks(t, cluster), 1)
			}
		})
	}
}

// A changed task is replaced once: the record then holds the new digest.
func TestExecute_AChangedTaskIsReplacedAndRecorded(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := jobCluster(t, migrationJob("v1", finishedConditions))
	recordingTasks(t, cluster, migrationJob("v1", nil))

	require.NoError(t, Execute(context.Background(), jobRequest(cluster, Options{Timeout: time.Second})))

	assert.Equal(t, []string{"jobs/migrate"}, cluster.deletes())
	tasks := writtenTasks(t, cluster)
	require.Len(t, tasks, 1)
	assert.Equal(t, taskDigest(migrationJob("v2", nil)), tasks[0].(map[string]any)["digest"])
}

// A task that is gone ran to its end when it has a TTL; without one somebody
// deleted it to run it again.
func TestWithoutFinishedTasks_ByTheRecordOfTheTask(t *testing.T) {
	captureLog(t)
	withTTL := migrationJob("v1", nil)
	withTTL.Object["spec"].(map[string]any)["ttlSecondsAfterFinished"] = int64(100)
	for name, tc := range map[string]struct {
		job  *unstructured.Unstructured
		kept int
	}{"with a TTL": {withTTL, 0}, "without a TTL": {migrationJob("v1", nil), 1}} {
		t.Run(name, func(t *testing.T) {
			cluster := newApplyCluster()
			record := cliOwnedInstanceWith("demo", "default", map[string]any{
				"group": "batch", "kind": "Job", "namespace": "default", "name": "migrate", "v": "v1", "component": "app",
			})
			require.NoError(t, cluster.dyn.Tracker().Create(inventory.ModuleInstanceGVR, record, "default"))
			rec, err := inventory.GetRecord(context.Background(), cluster.client, "demo", "default")
			require.NoError(t, err)
			rec.Tasks = []inventory.Task{{Namespace: "default", Name: "migrate", Digest: taskDigest(tc.job)}}
			rec.LastAppliedRenderDigest = "sha256:other"

			kept, _ := WithoutFinishedTasks(context.Background(), cluster.client, []*unstructured.Unstructured{tc.job}, rec, "sha256:now", output.InstanceLogger("demo"))
			assert.Len(t, kept, tc.kept)
		})
	}
}

// The task record drops a Job the record lists no more and keeps one the apply
// did not touch.
func TestAppliedTasks(t *testing.T) {
	prev := &inventory.Record{Tasks: []inventory.Task{{Namespace: "default", Name: "kept", Digest: "a"}, {Namespace: "default", Name: "pruned", Digest: "b"}}}
	job := migrationJob("v1", nil)
	entry := func(name string) k8sinventory.Entry {
		return k8sinventory.Entry{Group: "batch", Kind: "Job", Namespace: "default", Name: name}
	}
	tasks := appliedTasks(prev, []*unstructured.Unstructured{job}, []k8sinventory.Entry{entry("kept"), entry("migrate")})
	assert.Equal(t, []inventory.Task{{Namespace: "default", Name: "kept", Digest: "a"}, {Namespace: "default", Name: "migrate", Digest: taskDigest(job)}}, tasks)
	assert.NotNil(t, appliedTasks(nil, nil, nil))
}

// A claim that already carries the render's identity, because the record write
// after its relabel failed, is still the instance's own.
func TestExecute_AClaimAlreadyRelabelledIsStillItsOwn(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := keptClusterOf()
	claim := liveClaim("data")
	labels := claim.GetLabels()
	labels[opmlabels.ModuleInstanceUUID] = "uuid-1"
	labels[opmlabels.ModuleInstanceName] = "demo"
	claim.SetLabels(labels)
	require.NoError(t, cluster.dyn.Tracker().Update(schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}, claim, "default"))

	require.NoError(t, Execute(context.Background(), cluster.request(Options{DeleteData: true}, "keep")))

	assert.Equal(t, []string{"persistentvolumeclaims/data"}, cluster.deletes())
}

// The record names both identities before a kept object changes the one it
// carries, so a failed write after it forgets nothing.
func TestExecute_TheRecordIsWrittenBeforeAKeptClaimIsRelabelled(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := keptClusterOf()

	require.NoError(t, Execute(context.Background(), cluster.request(Options{}, "keep")))

	writes := cluster.writes()
	record := slices.Index(writes, "patch moduleinstances/status demo")
	relabel := slices.Index(writes, "patch persistentvolumeclaims data")
	require.GreaterOrEqual(t, record, 0, writes)
	assert.Greater(t, relabel, record, writes)
	assert.Equal(t, "uuid-old", cluster.writtenDocument(t, "status")["status"].(map[string]any)["previousInstanceUUID"])
}
