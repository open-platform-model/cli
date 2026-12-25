package apply

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// applyModuleInstance serves a server-side apply of a ModuleInstance the way
// the API server does: the spec write keeps the status and the status write
// keeps the spec, every write moves the resourceVersion, and a write that
// carries another resourceVersion is a Conflict.
func applyModuleInstance(tracker k8stesting.ObjectTracker, patch k8stesting.PatchAction) (bool, runtime.Object, error) {
	applied := &unstructured.Unstructured{}
	if err := json.Unmarshal(patch.GetPatch(), applied); err != nil {
		return true, nil, err
	}
	live, err := tracker.Get(inventory.ModuleInstanceGVR, patch.GetNamespace(), patch.GetName())
	if apierrors.IsNotFound(err) && patch.GetSubresource() == "" {
		applied.SetResourceVersion("1")
		applied.SetUID("uid-created")
		return true, applied, tracker.Create(inventory.ModuleInstanceGVR, applied, patch.GetNamespace())
	}
	if err != nil {
		return true, nil, err
	}
	next := live.(*unstructured.Unstructured).DeepCopy()
	if want := applied.GetResourceVersion(); want != "" && want != next.GetResourceVersion() {
		return true, nil, apierrors.NewConflict(moduleInstanceGR, patch.GetName(), errors.New("the object has been modified"))
	}
	if patch.GetSubresource() == "status" {
		next.Object["status"] = applied.Object["status"]
	} else {
		next.Object["spec"] = applied.Object["spec"]
	}
	bumpResourceVersion(next)
	return true, next, tracker.Update(inventory.ModuleInstanceGVR, next, patch.GetNamespace())
}

func bumpResourceVersion(obj *unstructured.Unstructured) {
	rv, _ := strconv.Atoi(obj.GetResourceVersion())
	obj.SetResourceVersion(strconv.Itoa(rv + 1))
}

// anotherApplyRecords stores what another apply of the instance records: the
// given ConfigMaps at the revision, under the render digest.
func (c *applyCluster) anotherApplyRecords(t *testing.T, revision int64, renderDigest string, configMaps ...string) {
	t.Helper()
	c.storeRecord(t, func(mi *unstructured.Unstructured) {
		other := cliOwnedInstance("demo", "default", configMaps...)
		status := other.Object["status"].(map[string]any)
		status["inventory"].(map[string]any)["revision"] = revision
		status["instanceUUID"] = "uuid-1"
		status["lastAppliedRenderDigest"] = renderDigest
		mi.Object["status"] = status
	})
}

// storeRecord changes the stored record, or creates it, as another client.
func (c *applyCluster) storeRecord(t *testing.T, change func(*unstructured.Unstructured)) {
	t.Helper()
	tracker := c.dyn.Tracker()
	live, err := tracker.Get(inventory.ModuleInstanceGVR, "default", "demo")
	if apierrors.IsNotFound(err) {
		mi := cliOwnedInstance("demo", "default")
		mi.SetUID("uid-other")
		change(mi)
		mi.SetResourceVersion("1")
		require.NoError(t, tracker.Create(inventory.ModuleInstanceGVR, mi, "default"))
		return
	}
	require.NoError(t, err)
	mi := live.(*unstructured.Unstructured).DeepCopy()
	change(mi)
	bumpResourceVersion(mi)
	require.NoError(t, tracker.Update(inventory.ModuleInstanceGVR, mi, "default"))
}

// before runs do once, before the cluster serves the first patch of resource
// and subresource.
func (c *applyCluster) before(resource, subresource string, do func()) {
	done := false
	c.dyn.PrependReactor("patch", resource, func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetSubresource() == subresource && !done {
			done = true
			do()
		}
		return false, nil, nil
	})
}

func (c *applyCluster) storedRecord(t *testing.T) *inventory.Record {
	t.Helper()
	rec, err := inventory.GetRecord(context.Background(), c.client, "demo", "default")
	require.NoError(t, err)
	require.NotNil(t, rec)
	return rec
}

// Another apply with another render records its objects while this one runs:
// no object of either is left out of the record, and this apply fails.
func TestExecute_AnotherApplyInBetweenLeavesNoObjectUnrecorded(t *testing.T) {
	recorded := func() *unstructured.Unstructured {
		mi := cliOwnedInstance("demo", "default", "shared")
		mi.SetUID("uid-1")
		mi.SetResourceVersion("7")
		return mi
	}
	for name, tc := range map[string]struct {
		objs []*unstructured.Unstructured
		// during is the patch the other apply finishes right before.
		resource, subresource string
		otherRevision         int64
	}{
		"while this apply sends its objects":           {[]*unstructured.Unstructured{recorded()}, "configmaps", "", 2},
		"between the spec and the status write":        {[]*unstructured.Unstructured{recorded()}, "moduleinstances", "status", 2},
		"first install, while it sends its objects":    {nil, "configmaps", "", 1},
		"first install, between the two record writes": {nil, "moduleinstances", "status", 1},
	} {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			logBuf := captureLog(t)
			cluster := newApplyCluster(tc.objs...)
			cluster.before(tc.resource, tc.subresource, func() {
				cluster.anotherApplyRecords(t, tc.otherRevision, "sha256:other", "shared", "only-theirs")
			})
			req := cluster.request(Options{}, "shared", "only-ours")
			req.Result.RenderDigest = "sha256:ours"

			err := Execute(context.Background(), req)

			requireExitCode(t, err, opmexit.ExitGeneralError)
			assert.Contains(t, logBuf.String(), "another opm command changed instance")
			rec := cluster.storedRecord(t)
			assert.ElementsMatch(t, []string{"shared", "only-theirs", "only-ours"}, entryNames(rec.Inventory.Entries))
			assert.Equal(t, int(tc.otherRevision)+1, rec.Inventory.Revision)
			assert.Empty(t, rec.LastAppliedRenderDigest, "the record claims no full apply")
			assert.Empty(t, cluster.deletes())
		})
	}
}

// Two applies of one render at the same moment install the same objects, so
// both succeed.
func TestExecute_AnotherApplyOfTheSameRenderIsNoFailure(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster()
	cluster.before("moduleinstances", "status", func() {
		cluster.anotherApplyRecords(t, 1, "sha256:ours", "one", "kept-claim")
	})
	req := cluster.request(Options{}, "one")
	req.Result.RenderDigest = "sha256:ours"

	require.NoError(t, Execute(context.Background(), req))

	rec := cluster.storedRecord(t)
	assert.ElementsMatch(t, []string{"one", "kept-claim"}, entryNames(rec.Inventory.Entries))
	assert.Equal(t, "sha256:ours", rec.LastAppliedRenderDigest)
}

// A write that leaves the inventory alone moves the resourceVersion too. It
// is no other apply: the record is written over it.
func TestExecute_AnotherWriteOfTheRecordIsNoFailure(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster(cliOwnedInstance("demo", "default", "one", "stale"), renderedConfigMap("stale"))
	cluster.before("moduleinstances", "status", func() {
		cluster.storeRecord(t, func(mi *unstructured.Unstructured) { mi.SetAnnotations(map[string]string{"a": "b"}) })
	})

	require.NoError(t, Execute(context.Background(), cluster.request(Options{}, "one")))

	assert.Equal(t, []string{"one"}, entryNames(cluster.storedRecord(t).Inventory.Entries))
	assert.Equal(t, []string{"configmaps/stale"}, cluster.deletes())
}

// A delete that ran during the apply removed the record: the apply records
// what it applied in a new one and fails, because the delete can have removed
// some of it.
func TestExecute_DeleteInBetweenFailsAndRecords(t *testing.T) {
	for _, moment := range []struct{ resource, subresource string }{{"configmaps", ""}, {"moduleinstances", "status"}} {
		withReleasedCLIVersion(t)
		captureLog(t)
		old := cliOwnedInstance("demo", "default", "one")
		old.SetUID("uid-1")
		cluster := newApplyCluster(old)
		cluster.before(moment.resource, moment.subresource, func() {
			require.NoError(t, cluster.dyn.Tracker().Delete(inventory.ModuleInstanceGVR, "default", "demo"))
		})

		err := Execute(context.Background(), cluster.request(Options{}, "one", "two"))

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.ElementsMatch(t, []string{"one", "two"}, entryNames(cluster.storedRecord(t).Inventory.Entries))
	}
}

// A failed apply records the union over what another apply recorded.
func TestExecute_FailedApplyKeepsWhatAnotherApplyRecorded(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster()
	cluster.refuseApply("bad", apierrors.NewForbidden(configMapGR, "bad", errors.New("denied")))
	cluster.before("moduleinstances", "", func() {
		cluster.anotherApplyRecords(t, 1, "sha256:other", "only-theirs")
	})

	err := Execute(context.Background(), cluster.request(Options{}, "one", "bad"))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.ElementsMatch(t, []string{"only-theirs", "one"}, entryNames(cluster.storedRecord(t).Inventory.Entries))
}

// A record that changes at every attempt fails the apply in the end.
func TestExecute_RecordThatNeverSettlesFails(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	fast := recordBackoff
	recordBackoff.Duration = 1
	t.Cleanup(func() { recordBackoff = fast })
	cluster := newApplyCluster()
	cluster.dyn.PrependReactor("patch", "moduleinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetSubresource() != "status" {
			return false, nil, nil
		}
		return true, nil, apierrors.NewConflict(moduleInstanceGR, "demo", errors.New("the object has been modified"))
	})

	err := Execute(context.Background(), cluster.request(Options{}, "one"))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, logBuf.String(), "failed to write ModuleInstance status")
	assert.Contains(t, logBuf.String(), "the applied resources are not recorded")
}

// A delete keeps a record another command wrote since the delete read it: it
// can list objects the delete never saw. Any other write is no reason to keep
// it.
func TestDeleteRecorded_KeepsARecordAnotherApplyWrote(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*testing.T, *applyCluster)
		kept   bool
	}{
		"inventory written": {func(t *testing.T, c *applyCluster) {
			c.anotherApplyRecords(t, 2, "sha256:other", "one", "new")
		}, true},
		"annotation written": {func(t *testing.T, c *applyCluster) {
			c.storeRecord(t, func(mi *unstructured.Unstructured) { mi.SetAnnotations(map[string]string{"a": "b"}) })
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			captureLog(t)
			mi := cliOwnedInstance("demo", "default", "one")
			mi.SetUID("uid-1")
			mi.SetResourceVersion("7")
			cluster := newApplyCluster(mi, renderedConfigMap("one"))
			// The fake tracker checks no precondition.
			cluster.dyn.PrependReactor("delete", "moduleinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
				pre := a.(k8stesting.DeleteActionImpl).DeleteOptions.Preconditions
				require.NotNil(t, pre)
				live, err := cluster.dyn.Tracker().Get(inventory.ModuleInstanceGVR, "default", "demo")
				require.NoError(t, err)
				if *pre.ResourceVersion != live.(*unstructured.Unstructured).GetResourceVersion() {
					return true, nil, apierrors.NewConflict(moduleInstanceGR, "demo", errors.New("precondition failed"))
				}
				return false, nil, nil
			})
			rec := cluster.storedRecord(t)
			tc.change(t, cluster)

			_, err := DeleteRecorded(context.Background(), DeleteRequest{
				Client: cluster.client, InstanceName: "demo", Namespace: "default",
				Record: rec, Live: []*unstructured.Unstructured{renderedConfigMap("one")}, Log: output.InstanceLogger("demo"),
			})

			if !tc.kept {
				require.NoError(t, err)
				_, getErr := cluster.dyn.Tracker().Get(inventory.ModuleInstanceGVR, "default", "demo")
				assert.True(t, apierrors.IsNotFound(getErr))
				return
			}
			require.ErrorIs(t, err, inventory.ErrRecordChanged)
			var recordErr *RecordDeleteError
			require.ErrorAs(t, err, &recordErr)
			assert.ElementsMatch(t, []string{"one", "new"}, entryNames(cluster.storedRecord(t).Inventory.Entries))
		})
	}
}

// A finalizer holds a deleted record. What an apply records in it is lost when
// the finalizer goes, so the apply stops, or fails when it finds it late.
func TestExecute_RecordThatIsBeingDeletedFails(t *testing.T) {
	deleting := func(mi *unstructured.Unstructured) {
		now := metav1.Now()
		mi.SetDeletionTimestamp(&now)
		mi.SetFinalizers([]string{"opmodel.dev/cleanup"})
	}
	for _, dryRun := range []bool{false, true} {
		withReleasedCLIVersion(t)
		captureLog(t)
		mi := cliOwnedInstance("demo", "default", "one")
		deleting(mi)
		cluster := newApplyCluster(mi)

		err := Execute(context.Background(), cluster.request(Options{DryRun: dryRun}, "one"))

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.Contains(t, err.Error(), "is being deleted")
		assert.Empty(t, cluster.writes())
	}

	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster(cliOwnedInstance("demo", "default", "one"))
	cluster.before("configmaps", "", func() { cluster.storeRecord(t, deleting) })

	err := Execute(context.Background(), cluster.request(Options{}, "one", "new"))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, logBuf.String(), "is being deleted")
	assert.ElementsMatch(t, []string{"one", "new"}, entryNames(cluster.storedRecord(t).Inventory.Entries))
}
