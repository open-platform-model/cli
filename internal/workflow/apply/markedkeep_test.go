package apply

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// markedReason is what the line of a marked object says at an apply.
const markedReason = "marked with opmodel.dev/keep; no longer tracked"

var secretGVR = schema.GroupVersionResource{Version: "v1", Resource: "secrets"}

func secretEntry(name string) map[string]any {
	return map[string]any{"group": "", "kind": "Secret", "namespace": "default", "name": name, "v": "v1", "component": "app"}
}

func namespaceEntry(name string) map[string]any {
	return map[string]any{"group": "", "kind": "Namespace", "namespace": "", "name": name, "v": "v1", "component": "app"}
}

// ownLive is a live object of the instance "demo" under identity.
func ownLive(kind, namespace, name, identity string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": kind, "metadata": map[string]any{"name": name},
	}}
	obj.SetNamespace(namespace)
	obj.SetLabels(map[string]string{
		opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: identity, opmlabels.ModuleInstanceName: "demo",
	})
	return obj
}

// marked sets the keep annotation of obj to "true".
func marked(obj *unstructured.Unstructured) *unstructured.Unstructured {
	obj.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: "true"})
	return obj
}

// recordOf is the CLI-owned record of "demo" under identity.
func recordOf(identity string, entries ...any) *unstructured.Unstructured {
	rec := cliOwnedInstanceWith("demo", "default", entries...)
	rec.Object["status"].(map[string]any)["instanceUUID"] = identity
	return rec
}

// markedCluster holds the instance "demo", whose record lists the ConfigMap
// "keep" that every apply here still renders, and a marked and an unmarked
// Secret that it does not.
func markedCluster() *applyCluster {
	return newApplyCluster(
		recordOf("uuid-1", configMapEntry("keep"), secretEntry("db"), secretEntry("old")),
		marked(ownLive("Secret", "default", "db", "uuid-1")), ownLive("Secret", "default", "old", "uuid-1"),
	)
}

// has reports whether the object is still in the namespace "default".
func (c *applyCluster) has(gvr schema.GroupVersionResource, name string) bool {
	_, err := c.dyn.Tracker().Get(gvr, "default", name)
	return err == nil
}

// linesWith counts the log lines that hold every part.
func linesWith(log string, parts ...string) int {
	n := 0
	for _, line := range strings.Split(log, "\n") {
		if logLine(line, parts...) != "" {
			n++
		}
	}
	return n
}

func TestExecute_PruneKeepsAMarkedObject(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := markedCluster()

	var err error
	stdout := captureStdout(t, func() {
		err = Execute(context.Background(), cluster.request(Options{}, "keep"))
	})
	require.NoError(t, err)

	assert.Equal(t, []string{"secrets/old"}, cluster.deletes())
	assert.True(t, cluster.has(secretGVR, "db"))
	entries, written := cluster.writtenInventory(t)
	require.True(t, written)
	assert.Equal(t, []string{"keep"}, entryNames(entries), "a marked object leaves the inventory")
	assert.Contains(t, stdout, "(1 stale resource(s) pruned)")

	log := logBuf.String()
	line := logLine(log, "Secret/default/db", "= kept")
	require.NotEmpty(t, line, "the marked Secret is listed as kept:\n%s", log)
	assert.Contains(t, line, "INFO")
	assert.Contains(t, line, markedReason)
	assert.NotContains(t, log, "WARN")
	assert.NotContains(t, log, "left behind")
}

// A mark that is taken off after the object left the inventory changes
// nothing: no later apply deletes it.
func TestExecute_AMarkTakenOffLaterDeletesNothing(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := markedCluster()
	captureStdout(t, func() {
		require.NoError(t, Execute(context.Background(), cluster.request(Options{}, "keep")))
	})
	require.NoError(t, cluster.dyn.Tracker().Update(secretGVR, ownLive("Secret", "default", "db", "uuid-1"), "default"))

	captureStdout(t, func() {
		require.NoError(t, Execute(context.Background(), cluster.request(Options{DeleteData: true}, "keep")))
	})

	assert.True(t, cluster.has(secretGVR, "db"))
	assert.Equal(t, []string{"secrets/old"}, cluster.deletes(), "the first apply deleted the unmarked one, the second nothing")
}

// A marked claim is listed once as kept and leaves the inventory, with and
// without --delete-data and in a dry run too. The flag is offered for the
// unmarked claim only.
func TestExecute_PruneKeepsAMarkedClaim(t *testing.T) {
	withReleasedCLIVersion(t)
	for _, deleteData := range []bool{false, true} {
		for _, dryRun := range []bool{false, true} {
			t.Run(fmt.Sprintf("deleteData=%v/dryRun=%v", deleteData, dryRun), func(t *testing.T) {
				logBuf := captureLog(t)
				cluster := newApplyCluster(
					recordOf("uuid-1", configMapEntry("keep"), claimEntry("data"), claimEntry("cache")),
					marked(ownLive("PersistentVolumeClaim", "default", "data", "uuid-1")),
					ownLive("PersistentVolumeClaim", "default", "cache", "uuid-1"),
				)

				captureStdout(t, func() {
					require.NoError(t, Execute(context.Background(), cluster.request(Options{DeleteData: deleteData, DryRun: dryRun}, "keep")))
				})

				log := logBuf.String()
				assert.True(t, cluster.has(claimGVR, "data"))
				assert.Equal(t, 1, linesWith(log, "PersistentVolumeClaim/default/data"), log)
				line := logLine(log, "PersistentVolumeClaim/default/data", "= kept")
				require.NotEmpty(t, line, log)
				assert.Contains(t, line, "INFO")
				if !dryRun {
					assert.Contains(t, line, markedReason)
				}
				assert.NotContains(t, log, "WARN")
				if deleteData {
					assert.NotContains(t, log, "--delete-data")
				} else {
					assert.NotEmpty(t, logLine(log, "1 stale PersistentVolumeClaim(s)", "--delete-data"), log)
				}

				entries, written := cluster.writtenInventory(t)
				if dryRun {
					assert.False(t, written)
					assert.Empty(t, cluster.deletes())
					return
				}
				require.True(t, written)
				if deleteData {
					assert.Equal(t, []string{"persistentvolumeclaims/cache"}, cluster.deletes())
					assert.Equal(t, []string{"keep"}, entryNames(entries))
				} else {
					assert.Empty(t, cluster.deletes())
					assert.ElementsMatch(t, []string{"keep", "cache"}, entryNames(entries))
				}
			})
		}
	}
}

// With a marked claim as the only stale one, --delete-data is not offered.
func TestExecute_AMarkedClaimAloneOffersNoFlag(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster(recordOf("uuid-1", configMapEntry("keep"), claimEntry("data")),
		marked(ownLive("PersistentVolumeClaim", "default", "data", "uuid-1")))

	captureStdout(t, func() {
		require.NoError(t, Execute(context.Background(), cluster.request(Options{}, "keep")))
	})

	assert.NotContains(t, logBuf.String(), "--delete-data")
	assert.NotEmpty(t, logLine(logBuf.String(), "PersistentVolumeClaim/default/data", "= kept"), logBuf.String())
}

// The mark of a claim goes between its first read and the rest of the apply:
// without --delete-data its disk still stays.
func TestExecute_AClaimWhoseMarkGoesDuringTheApplyStays(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster(recordOf("uuid-1", configMapEntry("keep"), claimEntry("data")),
		ownLive("PersistentVolumeClaim", "default", "data", "uuid-1"))
	reads := 0
	cluster.dyn.PrependReactor("get", "persistentvolumeclaims", func(k8stesting.Action) (bool, runtime.Object, error) {
		reads++
		if reads > 1 {
			return false, nil, nil
		}
		return true, marked(ownLive("PersistentVolumeClaim", "default", "data", "uuid-1")), nil
	})

	captureStdout(t, func() {
		require.NoError(t, Execute(context.Background(), cluster.request(Options{}, "keep")))
	})

	require.Positive(t, reads)
	assert.Empty(t, cluster.deletes())
	assert.True(t, cluster.has(claimGVR, "data"))
}

func TestExecute_DryRunListsAMarkedObjectAsKept(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := markedCluster()

	require.NoError(t, Execute(context.Background(), cluster.request(Options{DryRun: true}, "keep")))

	log := logBuf.String()
	line := logLine(log, "Secret/default/db", "= kept")
	require.NotEmpty(t, line, log)
	assert.Contains(t, line, "INFO")
	assert.Equal(t, 1, linesWith(log, "Secret/default/db"), log)
	assert.NotContains(t, log, "would keep")
	assert.NotContains(t, log, "WARN")
	assert.NotEmpty(t, logLine(log, "Secret/default/old", "would prune"), log)
	assert.Contains(t, log, "1 would be pruned")
	assert.Empty(t, cluster.deletes())
	assert.Empty(t, cluster.stored())
}

// An account that may not delete: the unmarked Secret fails and stays in the
// inventory for the next apply, and the marked one is kept all the same.
func TestExecute_AMarkedObjectBesideAFailedPrune(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := markedCluster()
	cluster.dyn.PrependReactor("delete", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(secretGVR.GroupResource(), "old", errors.New("no RBAC"))
	})

	var err error
	captureStdout(t, func() {
		err = Execute(context.Background(), cluster.request(Options{}, "keep"))
	})

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, err.Error(), "1 stale resource(s) could not be pruned")
	entries, _ := cluster.writtenInventory(t)
	assert.Equal(t, []string{"keep", "old"}, entryNames(entries))
	assert.NotEmpty(t, logLine(logBuf.String(), "Secret/default/db", "= kept"), logBuf.String())
}

// --no-prune deletes nothing and forgets nothing: every stale object of the
// instance stays in the inventory, marked or not. A marked object of another
// instance is not taken in.
func TestExecute_NoPruneRecordsMarkedObjects(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster(
		recordOf("uuid-1", configMapEntry("keep"), secretEntry("db"), secretEntry("old"), secretEntry("theirs"), claimEntry("data"), namespaceEntry("apps")),
		marked(ownLive("Secret", "default", "db", "uuid-1")), ownLive("Secret", "default", "old", "uuid-1"),
		marked(ownLive("Secret", "default", "theirs", "uuid-other")),
		marked(ownLive("PersistentVolumeClaim", "default", "data", "uuid-1")),
		marked(ownLive("Namespace", "", "apps", "uuid-1")),
	)

	captureStdout(t, func() {
		require.NoError(t, Execute(context.Background(), cluster.request(Options{NoPrune: true}, "keep")))
	})

	assert.Contains(t, logBuf.String(), "prunes those that nothing keeps", "the line promises no prune of a marked object")
	assert.Empty(t, cluster.deletes())
	entries, written := cluster.writtenInventory(t)
	require.True(t, written)
	assert.ElementsMatch(t, []string{"keep", "db", "old", "data", "apps"}, entryNames(entries))
}

// An apply under a new identity gives it to the marked object that it keeps in
// the inventory, and leaves the mark.
func TestExecute_AMarkedObjectGetsTheNewIdentity(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster(recordOf("uuid-old", configMapEntry("keep"), secretEntry("db")),
		renderedConfigMap("keep"), marked(ownLive("Secret", "default", "db", "uuid-old")))

	captureStdout(t, func() {
		require.NoError(t, Execute(context.Background(), cluster.request(Options{NoPrune: true}, "keep")))
	})

	entries, _ := cluster.writtenInventory(t)
	assert.ElementsMatch(t, []string{"keep", "db"}, entryNames(entries))
	live, err := cluster.dyn.Tracker().Get(secretGVR, "default", "db")
	require.NoError(t, err)
	secret := live.(*unstructured.Unstructured)
	assert.Equal(t, "uuid-1", secret.GetLabels()[opmlabels.ModuleInstanceUUID])
	assert.Equal(t, "true", secret.GetAnnotations()[opmlabels.AnnotationKeep])
}

func TestExecute_AMarkedFinishedTaskIsReplaced(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := jobCluster(t, marked(migrationJob("v1", finishedConditions)))
	require.NoError(t, Execute(context.Background(), jobRequest(cluster, Options{Timeout: time.Second})), "%s", logBuf)
	assert.Equal(t, []string{"jobs/migrate"}, cluster.deletes())
	assert.Contains(t, cluster.stored(), "patch jobs migrate")
	assert.NotEmpty(t, logLine(logBuf.String(), "Job/default/migrate", "replaced"), logBuf.String())

	logBuf = captureLog(t)
	cluster = jobCluster(t, marked(migrationJob("v1", finishedConditions)))
	require.NoError(t, Execute(context.Background(), jobRequest(cluster, Options{DryRun: true})), "%s", logBuf)
	assert.Empty(t, cluster.deletes())
	assert.NotEmpty(t, logLine(logBuf.String(), "Job/default/migrate", "would replace"), logBuf.String())
}
