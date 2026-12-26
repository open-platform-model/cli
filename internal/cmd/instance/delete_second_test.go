package instance

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

func deploymentAt(namespace, name string, replicas int64) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": name, "namespace": namespace},
		"spec":     map[string]any{"replicas": replicas},
	}}
}

func deleteDemo(t *testing.T, client func() (string, error)) (string, error) {
	t.Helper()
	var err error
	out := captureOutput(t, func() { _, err = client() })
	return out, err
}

// The refusal names the Deployment that runs, also the earlier install's, and
// says what scaling it to zero leaves behind.
func TestDelete_RefusalNamesTheDeploymentThatRuns(t *testing.T) {
	_, deleted, err := handoverDelete(t, deleteFlags{Timeout: 300 * time.Millisecond}, nil, 0,
		deploymentAt(inventory.ControllerNamespace, inventory.ControllerDeploymentName, 0),
		deploymentAt(inventory.EarlierControllerNamespace, inventory.EarlierControllerDeployment, 1),
		handedOver(t, "Progressing", 1, true, "first"), ownedConfigMap("first"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "kubectl -n opm-operator-system scale deploy opm-operator-controller-manager --replicas=0")
	assert.NotContains(t, err.Error(), "deploy opm-controller-manager")
	assert.Contains(t, err.Error(), "Terminating")
	assert.Empty(t, deleted)
}

// A caller who may read opm-system, and finds no running controller there,
// does not wait for the namespace of the earlier install, and is told.
func TestDelete_UnreadEarlierNamespaceDoesNotWait(t *testing.T) {
	client, fake := fakeClusterClient(handedOver(t, "Progressing", 1, true, "first"), ownedConfigMap("first"))
	fake.PrependReactor("get", "deployments", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() == inventory.EarlierControllerNamespace {
			return true, nil, forbiddenRead("deployments", inventory.EarlierControllerDeployment)
		}
		return false, nil, nil
	})

	start := time.Now()
	out, err := deleteDemo(t, func() (string, error) {
		return "", confirmAndDelete(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
			deleteFlags{SkipConfirm: true, Timeout: time.Minute}, strings.NewReader(""), output.InstanceLogger("demo"))
	})

	require.NoError(t, err)
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Contains(t, out, "opm-operator-system")
	assert.Contains(t, out, "would not be seen")
}

// Reads that fail at the end of the short wait do not refuse the delete of an
// instance the controller never took over.
func TestDelete_FailedReadAtTheEndOfTheGrace(t *testing.T) {
	grace := inventory.HandoverGrace
	inventory.HandoverGrace = 300 * time.Millisecond
	t.Cleanup(func() { inventory.HandoverGrace = grace })

	mi := handedOver(t, "", 0, false, "first")
	client, fake := fakeClusterClient(append(runningControllerObjects(), mi, ownedConfigMap("first"))...)
	var start time.Time
	failed := false
	fake.PrependReactor("get", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		if start.IsZero() {
			start = time.Now()
		}
		// The one read that ends the wait.
		if !failed && time.Since(start) >= inventory.HandoverGrace-10*time.Millisecond {
			failed = true
			return true, nil, apierrors.NewInternalError(errors.New("etcd leader changed"))
		}
		return false, nil, nil
	})

	out, err := deleteDemo(t, func() (string, error) {
		return "", confirmAndDelete(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
			deleteFlags{SkipConfirm: true, Timeout: time.Minute}, strings.NewReader(""), output.InstanceLogger("demo"))
	})

	require.True(t, failed)
	require.NoError(t, err)
	assert.Contains(t, out, "could not be read again")
}

// releasedScenario is apps/demo with its own claim and one the user took the
// instance label off.
func releasedScenario(t *testing.T) []runtime.Object {
	t.Helper()
	claim := func(name string, labels map[string]string) *unstructured.Unstructured {
		c := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "v1", "kind": "PersistentVolumeClaim",
			"metadata": map[string]any{"name": name, "namespace": "apps"},
		}}
		c.SetLabels(labels)
		return c
	}
	mi := moduleInstanceObj("apps", "demo")
	require.NoError(t, unstructured.SetNestedField(mi.Object, inventory.OwnerCLI, "spec", "owner"))
	require.NoError(t, unstructured.SetNestedField(mi.Object, "uuid-1", "status", "instanceUUID"))
	require.NoError(t, unstructured.SetNestedSlice(mi.Object, []any{
		map[string]any{"kind": "PersistentVolumeClaim", "namespace": "apps", "name": "old", "v": "v1"},
		map[string]any{"kind": "PersistentVolumeClaim", "namespace": "apps", "name": "own", "v": "v1"},
	}, "status", "inventory", "entries"))
	return []runtime.Object{mi,
		claim("old", map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "uuid-1"}),
		claim("own", map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "uuid-1", opmlabels.ModuleInstanceName: "demo"}),
	}
}

// Neither the question nor the closing lines count a released claim as the
// instance's.
func TestDelete_ReleasedClaimIsNotPromised(t *testing.T) {
	run := func(flags deleteFlags, in string) string {
		client, _ := fakeClusterClient(releasedScenario(t)...)
		out, err := deleteDemo(t, func() (string, error) {
			return "", confirmAndDelete(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
				flags, strings.NewReader(in), output.InstanceLogger("demo"))
		})
		require.NoError(t, err)
		return out
	}

	question := run(deleteFlags{DeleteData: true}, "n\n")
	assert.Contains(t, question, "apps/own")
	assert.NotContains(t, question, "apps/old")

	kept := run(deleteFlags{SkipConfirm: true}, "")
	assert.Contains(t, kept, "Kept 1 PersistentVolumeClaim(s)")
	assert.Contains(t, kept, "kubectl delete pvc own -n apps")
	assert.NotContains(t, kept, "kubectl delete pvc old")
	assert.Contains(t, kept, "old no longer has the label")
}

// diff does not promise that the controller removes a released claim.
func TestControllerFates_ReleasedClaim(t *testing.T) {
	stale := []k8sinventory.Entry{{Kind: "PersistentVolumeClaim", Namespace: "apps", Name: "old", Version: "v1"}}
	live := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "PersistentVolumeClaim",
		"metadata": map[string]any{"name": "old", "namespace": "apps", "labels": map[string]any{opmlabels.ModuleInstanceUUID: "uuid-1"}},
	}}
	rec := &inventory.Record{Prune: true, DataPolicy: dataPolicyDelete}

	fates := controllerFates(rec, stale, []*unstructured.Unstructured{live})

	fate := fates[fateKey("PersistentVolumeClaim", "apps", "old")]
	assert.Contains(t, fate, "controller 1.5.0 and later keep it")
	assert.Contains(t, fate, "an older controller removes it")
}
