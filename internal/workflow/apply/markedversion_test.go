package apply

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

const takingBack = "taking back"

// A first install that finds only marked objects says in one line, which is no
// warning, that it takes them back, and it does.
func TestExecute_FirstInstallTakesMarkedObjectsBack(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster(marked(liveManagedConfigMap("a")), marked(liveManagedConfigMap("b")))

	require.NoError(t, Execute(context.Background(), cluster.request(Options{WarnUnrecorded: true}, "a", "b", "c")))

	log := logBuf.String()
	line := logLine(log, "taking back 2 object(s) that opmodel.dev/keep kept")
	require.NotEmpty(t, line, log)
	assert.Contains(t, line, "INFO")
	assert.Equal(t, 1, strings.Count(log, takingBack))
	assert.NotContains(t, log, firstInstallWarning)
	assert.NotContains(t, log, "WARN")
	entries, written := cluster.writtenInventory(t)
	require.True(t, written)
	assert.ElementsMatch(t, []string{"a", "b", "c"}, entryNames(entries))
}

func TestExecute_DryRunFirstInstallWouldTakeMarkedObjectsBack(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster(marked(liveManagedConfigMap("a")), marked(liveManagedConfigMap("b")))

	require.NoError(t, Execute(context.Background(), cluster.request(Options{WarnUnrecorded: true, DryRun: true}, "a", "b", "c")))

	log := logBuf.String()
	line := logLine(log, "a real apply would take back 2 object(s) that opmodel.dev/keep kept")
	require.NotEmpty(t, line, log)
	assert.Contains(t, line, "INFO")
	assert.NotContains(t, log, takingBack, "a dry run takes nothing back")
	assert.NotContains(t, log, firstInstallWarning)
	_, written := cluster.writtenInventory(t)
	assert.False(t, written)
}

// With other objects beside the marked ones, the warning stands and counts
// only the others. The value "false" is no mark.
func TestExecute_FirstInstallWarningCountsNoMarkedObject(t *testing.T) {
	for name, dryRun := range map[string]bool{"apply": false, "dry run": true} {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			logBuf := captureLog(t)
			other := liveManagedConfigMap("b")
			other.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: "false"})
			cluster := newApplyCluster(marked(liveManagedConfigMap("a")), other)

			require.NoError(t, Execute(context.Background(), cluster.request(Options{WarnUnrecorded: true, DryRun: dryRun}, "a", "b", "c")))

			log := logBuf.String()
			assert.Equal(t, 1, strings.Count(log, firstInstallWarning))
			assert.Contains(t, log, "1 of 3 rendered resource(s)")
			assert.NotContains(t, log, takingBack)
			assert.NotContains(t, log, "take back")
		})
	}
}

// Nothing is taken back when the instance has a record, and a caller that asks
// for no first-install warning gets no line either.
func TestExecute_NoTakingBackWithoutCause(t *testing.T) {
	for name, tc := range map[string]struct {
		opts Options
		objs []*unstructured.Unstructured
	}{
		"a record that lists the object": {Options{WarnUnrecorded: true},
			[]*unstructured.Unstructured{cliOwnedInstance("demo", "default", "a"), marked(liveManagedConfigMap("a"))}},
		"not asked for": {Options{}, []*unstructured.Unstructured{marked(liveManagedConfigMap("a"))}},
	} {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			logBuf := captureLog(t)

			require.NoError(t, Execute(context.Background(), newApplyCluster(tc.objs...).request(tc.opts, "a")))

			assert.NotContains(t, logBuf.String(), takingBack)
			assert.NotContains(t, logBuf.String(), firstInstallWarning)
		})
	}
}

// demoObject is a live object of the controller-managed instance "hello".
func demoObject(kind, name, identity string) *unstructured.Unstructured {
	obj := ownLive(kind, "demo", name, identity)
	labels := obj.GetLabels()
	labels[opmlabels.ManagedBy] = opmlabels.ManagedByController
	labels[opmlabels.ModuleInstanceName] = "hello"
	obj.SetLabels(labels)
	return obj
}

// previewHello is the log of a dry run whose render is empty, for an instance
// that tracks objects, in a cluster whose Platform reports version; an empty
// version is a Platform that may not be read.
func previewHello(t *testing.T, version string, rec *inventory.Record, denied string, objects ...*unstructured.Unstructured) (string, *applyCluster) {
	t.Helper()
	live := append(make([]*unstructured.Unstructured, 0, 1+len(objects)), makePlatform(version))
	rec.InstanceUUID, rec.Inventory.Entries = guardedUUID, nil
	for _, o := range objects {
		rec.Inventory.Entries = append(rec.Inventory.Entries, k8sinventory.NewEntry(o))
		live = append(live, o)
	}
	cluster := newApplyCluster(live...)
	deny := func(resource string) {
		cluster.dyn.PrependReactor("get", resource, func(a k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewForbidden(a.GetResource().GroupResource(), "", assert.AnError)
		})
	}
	if version == "" {
		deny("platforms")
	}
	if denied != "" {
		deny(denied)
	}
	logs := captureLog(t)
	req := controllerOwnedRequest(guardedResult())
	req.K8sClient, req.Options.Force, req.Log = cluster.client, true, output.InstanceLogger("hello")
	captureStdout(t, func() {
		require.NoError(t, previewThinEditor(context.Background(), req, rec))
	})
	assert.Empty(t, cluster.writes(), "a dry run writes nothing")
	return logs.String(), cluster
}

const unknownsMark = "does not know the mark opmodel.dev/keep"

func TestPreviewThinEditor_MarkedObjectByTheVersionOfTheController(t *testing.T) {
	objects := func() []*unstructured.Unstructured {
		return []*unstructured.Unstructured{marked(demoObject("Secret", "login", guardedUUID)), demoObject("Secret", "old", guardedUUID)}
	}

	t.Run("knows the mark", func(t *testing.T) {
		log, _ := previewHello(t, "1.7.0", prunedRecord(true), "", objects()...)

		line := logLine(log, "Secret/demo/login", "= kept")
		require.NotEmpty(t, line, log)
		assert.Contains(t, line, "marked with opmodel.dev/keep")
		assert.NotContains(t, line, "older than")
		assert.Contains(t, log, "the controller would remove 1 resource(s)")
		assert.Empty(t, logLine(log, "Secret/demo/login", output.StatusWouldPrune))
		assert.NotEmpty(t, logLine(log, "Secret/demo/old", output.StatusWouldPrune), log)
		assert.NotContains(t, log, unknownsMark)
	})
	t.Run("is older", func(t *testing.T) {
		log, _ := previewHello(t, "1.6.0", prunedRecord(true), "", objects()...)

		assert.Contains(t, log, "the controller would remove 2 resource(s)")
		assert.NotEmpty(t, logLine(log, "Secret/demo/login", output.StatusWouldPrune), log)
		assert.Empty(t, logLine(log, "Secret/demo/login", "= kept"))
		assert.NotEmpty(t, logLine(log, "WARN", "The controller in this cluster (1.6.0) "+unknownsMark), log)
	})
	t.Run("cannot be read", func(t *testing.T) {
		log, _ := previewHello(t, "", prunedRecord(true), "", objects()...)

		line := logLine(log, "Secret/demo/login", "= kept")
		require.NotEmpty(t, line, log)
		assert.Contains(t, line, "marked with opmodel.dev/keep; a controller older than 1.7.0 removes it")
		assert.Contains(t, log, "the controller would remove 1 resource(s)")
		assert.NotContains(t, log, unknownsMark)
	})
}

// With spec.dataPolicy Delete the mark is all that keeps a claim. Without it,
// an old controller keeps the claim too.
func TestPreviewThinEditor_MarkedClaim(t *testing.T) {
	const claim = "PersistentVolumeClaim/demo/photos"
	object := func() *unstructured.Unstructured {
		return marked(demoObject("PersistentVolumeClaim", "photos", guardedUUID))
	}
	policy := func(p string) *inventory.Record {
		rec := prunedRecord(true)
		rec.DataPolicy = p
		return rec
	}

	log, _ := previewHello(t, "1.7.0", policy("Delete"), "", object())
	assert.NotEmpty(t, logLine(log, claim, "= kept", "marked with opmodel.dev/keep"), log)
	assert.NotContains(t, log, "would remove")

	log, _ = previewHello(t, "1.6.0", policy("Delete"), "", object())
	assert.NotEmpty(t, logLine(log, claim, output.StatusWouldPrune), log)
	assert.NotEmpty(t, logLine(log, "WARN", unknownsMark), log)

	log, _ = previewHello(t, "1.6.0", policy(""), "", object())
	assert.NotEmpty(t, logLine(log, claim, "= kept"), log)
	assert.Empty(t, logLine(log, claim, output.StatusWouldPrune), log)
}

// An object that may not be read is listed as one without a mark, a marked
// object of another instance is not called kept by its mark, and without
// spec.prune nothing is read for a mark.
func TestPreviewThinEditor_NoWordOfAMark(t *testing.T) {
	log, _ := previewHello(t, "1.7.0", prunedRecord(true), "secrets", marked(demoObject("Secret", "login", guardedUUID)))
	assert.NotEmpty(t, logLine(log, "Secret/demo/login", output.StatusWouldPrune), log)
	assert.NotContains(t, log, "marked with")

	log, _ = previewHello(t, "1.7.0", prunedRecord(true), "", marked(demoObject("Secret", "theirs", otherIdentity)))
	assert.NotContains(t, log, "marked with")

	log, _ = previewHello(t, "1.6.0", prunedRecord(true), "", demoObject("Secret", "old", guardedUUID))
	assert.NotContains(t, log, unknownsMark, "nothing is marked")

	log, cluster := previewHello(t, "1.6.0", prunedRecord(false), "", marked(demoObject("Secret", "login", guardedUUID)))
	assert.Contains(t, log, "the controller would keep 1 resource(s)")
	assert.NotContains(t, log, unknownsMark)
	for _, a := range cluster.dyn.Actions() {
		assert.NotEqual(t, "secrets", a.GetResource().Resource)
	}
}
