package instance

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// handedOver is a CLI-owned instance at generation 2 that records the given
// ConfigMaps; readyReason and observed are its Ready condition.
func handedOver(t *testing.T, readyReason string, observed int64, finalizer bool, configMaps ...string) *unstructured.Unstructured {
	t.Helper()
	mi := moduleInstanceObj("apps", "demo")
	mi.SetGeneration(2)
	if finalizer {
		mi.SetFinalizers([]string{inventory.CleanupFinalizer})
	}
	require.NoError(t, unstructured.SetNestedField(mi.Object, inventory.OwnerCLI, "spec", "owner"))
	entries := make([]any, 0, len(configMaps))
	for _, name := range configMaps {
		entries = append(entries, map[string]any{"kind": "ConfigMap", "namespace": "apps", "name": name, "v": "v1"})
	}
	require.NoError(t, unstructured.SetNestedSlice(mi.Object, entries, "status", "inventory", "entries"))
	if readyReason != "" {
		require.NoError(t, unstructured.SetNestedSlice(mi.Object, []any{map[string]any{
			"type": "Ready", "status": "Unknown", "reason": readyReason, "observedGeneration": observed,
		}}, "status", "conditions"))
	}
	return mi
}

func ownedConfigMap(name string) *unstructured.Unstructured {
	cm := trackedConfigMap(name)
	cm.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI})
	return cm
}

// handoverDelete deletes apps/demo. The first reads of the record give stale,
// every later one the cluster's own object.
func handoverDelete(t *testing.T, flags deleteFlags, stale *unstructured.Unstructured, staleReads int, objs ...runtime.Object) (out string, deleted []string, err error) {
	t.Helper()
	client, fake := fakeClusterClient(objs...)
	reads := 0
	fake.PrependReactor("get", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		reads++
		if stale != nil && reads <= staleReads {
			return true, stale.DeepCopy(), nil
		}
		return false, nil, nil
	})
	flags.SkipConfirm = true
	out = captureOutput(t, func() {
		err = confirmAndDelete(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
			flags, strings.NewReader(""), output.InstanceLogger("demo"))
	})
	for _, a := range fake.Actions() {
		if del, ok := a.(k8stesting.DeleteAction); ok && a.GetResource().Resource == "configmaps" {
			deleted = append(deleted, del.GetName())
		}
	}
	return out, deleted, err
}

// Right after a change of owner the delete waits for the controller, so that it
// deletes by the list the controller's last apply left.
func TestDelete_WaitsForTheControllerToSeeTheNewOwner(t *testing.T) {
	before := handedOver(t, "Progressing", 1, true, "first")
	after := handedOver(t, "ManagedExternally", 2, true, "first", "second")

	_, deleted, err := handoverDelete(t, deleteFlags{Timeout: time.Minute}, before, 3,
		append(runningControllerObjects(), after, ownedConfigMap("first"), ownedConfigMap("second"))...)

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"first", "second"}, deleted, "the object the apply added goes too")
}

// A controller that took the instance over and never answers: nothing is
// deleted on a list that may grow.
func TestDelete_NoAnswerDeletesNothing(t *testing.T) {
	mi := handedOver(t, "Progressing", 1, true, "first")

	_, deleted, err := handoverDelete(t, deleteFlags{Timeout: 300 * time.Millisecond}, nil, 0,
		append(runningControllerObjects(), mi, ownedConfigMap("first"))...)

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, err.Error(), "nothing was deleted")
	assert.Empty(t, deleted)
}

// What must not wait, or not for long.
func TestDelete_HandoverDoesNotBlock(t *testing.T) {
	grace := inventory.HandoverGrace
	inventory.HandoverGrace = 300 * time.Millisecond
	t.Cleanup(func() { inventory.HandoverGrace = grace })

	cases := map[string]struct {
		mi         *unstructured.Unstructured
		controller bool
		says       string
	}{
		"no controller in the cluster":            {mi: handedOver(t, "Progressing", 1, true, "first")},
		"acknowledged":                            {mi: handedOver(t, "ManagedExternally", 2, true, "first"), controller: true},
		"never taken over, no answer":             {mi: handedOver(t, "", 0, false, "first"), controller: true, says: "did not answer"},
		"acknowledged once, silent since":         {mi: handedOver(t, "ManagedExternally", 1, true, "first"), controller: true, says: "did not answer"},
		"an instance the controller never worked": {mi: handedOver(t, "ManagedExternally", 1, false, "first"), controller: true, says: "did not answer"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			objs := []runtime.Object{tc.mi, ownedConfigMap("first")}
			if tc.controller {
				objs = append(objs, runningControllerObjects()...)
			}

			out, deleted, err := handoverDelete(t, deleteFlags{Timeout: 400 * time.Millisecond}, nil, 0, objs...)

			require.NoError(t, err)
			assert.Equal(t, []string{"first"}, deleted)
			if tc.says != "" {
				assert.Contains(t, out, tc.says)
			} else {
				assert.NotContains(t, out, "waiting for the controller to see")
			}
		})
	}
}
