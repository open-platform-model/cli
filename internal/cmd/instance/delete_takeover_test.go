package instance

import (
	"context"
	"testing"
	"time"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

func untakenRecord() *inventory.Record {
	return &inventory.Record{
		Name: "demo", Namespace: "apps", Owner: inventory.OwnerController, Prune: true,
		Inventory: inventory.Inventory{Entries: []k8sinventory.Entry{
			{Version: "v1", Kind: "ConfigMap", Namespace: "apps", Name: "web"},
		}},
	}
}

func wireRecordObj(finalizers ...string) *unstructured.Unstructured {
	obj := moduleInstanceObj("apps", "demo", finalizers...)
	obj.Object["spec"] = map[string]any{"owner": "controller", "prune": true}
	obj.Object["status"] = map[string]any{"inventory": map[string]any{"entries": []any{
		map[string]any{"group": "", "kind": "ConfigMap", "namespace": "apps", "name": "web", "v": "v1"},
	}}}
	return obj
}

func shortTakeoverPoll(t *testing.T) {
	t.Helper()
	prev := takeoverPollInterval
	takeoverPollInterval = 5 * time.Millisecond
	t.Cleanup(func() { takeoverPollInterval = prev })
}

// A controller that has not seen the instance yet holds nothing: a delete
// would remove the record and leave the resources running. It is refused.
func TestDeleteControllerOwned_RefusesBeforeTheControllerTakesOver(t *testing.T) {
	shortTakeoverPoll(t)
	client, fake := fakeClusterClient(append(readyController(moduleInstanceCRD(true)), wireRecordObj())...)

	var runErr error
	out := captureOutput(t, func() {
		runErr = deleteControllerOwned(context.Background(), client, untakenRecord(), confirmYes, 40*time.Millisecond, false, output.InstanceLogger("demo"))
	})

	requireExitCode(t, runErr, opmexit.ExitValidationError)
	assert.Contains(t, runErr.Error(), "did not take over")
	assert.Contains(t, runErr.Error(), "Nothing was deleted")
	assert.Contains(t, out, "waiting up to")
	assert.NotContains(t, out, "pruned")
	_, err := fake.Tracker().Get(inventory.ModuleInstanceGVR, "apps", "demo")
	assert.NoError(t, err, "the record is kept")
}

// Once the finalizer comes the delete goes on, and a resource that is still in
// the cluster afterwards is not counted as pruned.
func TestDeleteControllerOwned_WaitsAndCountsOnlyWhatIsGone(t *testing.T) {
	shortTakeoverPoll(t)
	web := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]any{"name": "web", "namespace": "apps"},
	}}
	client, fake := fakeClusterClient(append(readyController(moduleInstanceCRD(true)), wireRecordObj(), web)...)
	reads := 0
	fake.PrependReactor("get", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		reads++
		if reads == 3 {
			return true, wireRecordObj(inventory.CleanupFinalizer), nil
		}
		return false, nil, nil
	})

	var runErr error
	out := captureOutput(t, func() {
		runErr = deleteControllerOwned(context.Background(), client, untakenRecord(), confirmYes, 5*time.Second, false, output.InstanceLogger("demo"))
	})

	require.NoError(t, runErr, out)
	assert.Contains(t, out, "0 of 1 tracked resource(s) are gone")
	assert.NotContains(t, out, "controller pruned 1 resources")
	assert.NotEmpty(t, lineWith(out, "ConfigMap/apps/web"), out)
}

func TestDeleteControllerOwned_DryRunSaysItWouldWait(t *testing.T) {
	client, _ := fakeClusterClient(append(readyController(moduleInstanceCRD(true)), wireRecordObj())...)

	var runErr error
	out := captureOutput(t, func() {
		runErr = deleteControllerOwned(context.Background(), client, untakenRecord(), confirmYes, time.Second, true, output.InstanceLogger("demo"))
	})

	require.NoError(t, runErr, out)
	assert.Contains(t, out, "has not taken over")
}
