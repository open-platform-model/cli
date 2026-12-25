package apply

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

var configMapGR = schema.GroupResource{Resource: "configmaps"}

// refuseApply makes the cluster refuse the apply of one ConfigMap.
func (c *applyCluster) refuseApply(name string, err error) {
	c.dyn.PrependReactor("patch", "configmaps", func(action k8stesting.Action) (bool, runtime.Object, error) {
		// Only the write meets this refusal: the dry run before it passes.
		if action.(k8stesting.PatchAction).GetName() == name && !isDryRun(action) {
			return true, nil, err
		}
		return false, nil, nil
	})
}

// isDryRun reports a server-side dry run.
func isDryRun(action k8stesting.Action) bool {
	patch, ok := action.(k8stesting.PatchActionImpl)
	return ok && len(patch.PatchOptions.DryRun) > 0
}

// writtenSpec and writtenStatus are the bodies of the last record writes; nil
// when there was none.
func (c *applyCluster) writtenDocument(t *testing.T, subresource string) map[string]any {
	t.Helper()
	var doc map[string]any
	for _, a := range c.dyn.Actions() {
		patch, ok := a.(k8stesting.PatchAction)
		if !ok || a.GetResource().Resource != "moduleinstances" || a.GetSubresource() != subresource {
			continue
		}
		doc = map[string]any{}
		require.NoError(t, json.Unmarshal(patch.GetPatch(), &doc))
	}
	return doc
}

func TestExecute_RefusedObjectStillRecordsWhatWasApplied(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster()
	cluster.refuseApply("bad", apierrors.NewForbidden(configMapGR, "bad", errors.New("denied by policy")))

	err := Execute(context.Background(), cluster.request(Options{}, "one", "bad", "two"))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	entries, written := cluster.writtenInventory(t)
	require.True(t, written, "the applied objects are recorded:\n%s", logBuf.String())
	assert.ElementsMatch(t, []string{"one", "two"}, entryNames(entries))
	assert.NotNil(t, cluster.writtenDocument(t, "")["spec"], "a first install writes the spec, which the CRD requires")
}

func TestExecute_PartialApplyRecordsTheUnionAndPrunesNothing(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	old := cliOwnedInstance("demo", "default", "keep", "stale")
	old.Object["status"].(map[string]any)["instanceUUID"] = "uuid-old"
	old.Object["status"].(map[string]any)["lastAppliedRenderDigest"] = "sha256:old"
	old.Object["status"].(map[string]any)["lastAppliedAt"] = "2026-01-02T03:04:05Z"
	old.Object["status"].(map[string]any)["requiredContracts"] = []any{"a.example/contract@v1"}
	cluster := newApplyCluster(old, renderedConfigMap("keep"), renderedConfigMap("stale"))
	cluster.dyn.PrependReactor("get", "customresourcedefinitions", func(k8stesting.Action) (bool, runtime.Object, error) {
		crd := makeModuleInstanceCRD(true, true)
		versions := crd.Object["spec"].(map[string]any)["versions"].([]any)
		root := versions[0].(map[string]any)["schema"].(map[string]any)["openAPIV3Schema"].(map[string]any)
		status := root["properties"].(map[string]any)["status"].(map[string]any)["properties"].(map[string]any)
		status["requiredContracts"] = map[string]any{"type": "array"}
		return true, crd, nil
	})
	cluster.refuseApply("bad", apierrors.NewForbidden(configMapGR, "bad", errors.New("denied")))

	err := Execute(context.Background(), cluster.request(Options{}, "keep", "bad", "new"))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Empty(t, cluster.deletes(), "a failed apply prunes nothing")
	entries, written := cluster.writtenInventory(t)
	require.True(t, written)
	assert.ElementsMatch(t, []string{"keep", "stale", "new"}, entryNames(entries))
	status := cluster.writtenDocument(t, "status")["status"].(map[string]any)
	// Written empty, so that another field manager's value does not stay.
	for _, key := range []string{"lastAppliedRenderDigest", "lastAppliedSourceDigest", "lastAppliedConfigDigest"} {
		assert.Equal(t, "", status[key], key)
		assert.Contains(t, status, key)
	}
	assert.Equal(t, "2026-01-02T03:04:05Z", status["lastAppliedAt"], "the time of the last full apply stays")
	assert.Equal(t, "uuid-1", status["instanceUUID"])
	assert.Equal(t, "uuid-old", status["previousInstanceUUID"], "objects may still carry the earlier identity")
	assert.Equal(t, []any{"a.example/contract@v1"}, status["requiredContracts"])
}

func TestExecute_AllRefusedFirstInstallWritesNoRecord(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster()
	cluster.refuseApply("bad", apierrors.NewForbidden(configMapGR, "bad", errors.New("denied")))

	err := Execute(context.Background(), cluster.request(Options{}, "bad"))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	_, written := cluster.writtenInventory(t)
	assert.False(t, written)
}

func TestExecute_CancelledApplyRecordsWhatWasApplied(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster(cliOwnedInstance("demo", "default", "stale"), renderedConfigMap("stale"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cluster.dyn.PrependReactor("patch", "configmaps", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if isDryRun(action) {
			return false, nil, nil
		}
		cancel()
		return false, nil, nil
	})

	err := Execute(ctx, cluster.request(Options{}, "one", "two", "three"))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, err.Error(), "interrupted")
	assert.Empty(t, cluster.deletes(), "an interrupted apply prunes nothing")
	entries, written := cluster.writtenInventory(t)
	require.True(t, written, logBuf.String())
	assert.ElementsMatch(t, []string{"stale", "one"}, entryNames(entries), "nothing was sent after the interrupt")
}
