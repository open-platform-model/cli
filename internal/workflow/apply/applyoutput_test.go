package apply

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	k8stesting "k8s.io/client-go/testing"
)

func countLines(log, fragment string) int {
	n := 0
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, fragment) {
			n++
		}
	}
	return n
}

func TestExecute_RefusedObjectIsReportedOnce(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster()
	cluster.refuseApply("bad", apierrors.NewForbidden(configMapGR, "bad", errors.New("denied by policy")))

	stdout := captureStdout(t, func() {
		assert.Error(t, Execute(context.Background(), cluster.request(Options{}, "one", "bad")))
	})

	log := logBuf.String()
	assert.Equal(t, 1, countLines(log, "denied by policy"), log)
	assert.NotContains(t, log, "successfully", log)
	assert.Equal(t, 1, countLines(log, "apply failed: 1 of 2 resource(s) refused"), log)
	assert.Empty(t, stdout, "no success line")
}

func TestExecute_MissingNamespaceIsOneLineWithItsRemedy(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster()
	missing := apierrors.NewNotFound(schema.GroupResource{Resource: "namespaces"}, "default")
	cluster.refuseApply("one", missing)
	cluster.refuseApply("two", missing)

	require.Error(t, Execute(context.Background(), cluster.request(Options{}, "one", "two")))

	log := logBuf.String()
	assert.Equal(t, 1, countLines(log, `namespace "default" does not exist`), log)
	assert.Contains(t, log, "--create-namespace")
	assert.NotContains(t, log, `namespaces "default" not found`, log)
}

func TestExecute_ImmutableFieldIsOneShortLineWithTheCommand(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster()
	dump := strings.Repeat(`core.PodTemplateSpec{Spec:core.PodSpec{Volumes:nil}}`, 20)
	cluster.refuseApply("job", apierrors.NewInvalid(schema.GroupKind{Kind: "ConfigMap"}, "job", field.ErrorList{
		field.Invalid(field.NewPath("spec", "template"), dump, "field is immutable"),
	}))

	require.Error(t, Execute(context.Background(), cluster.request(Options{}, "job")))

	log := logBuf.String()
	assert.NotContains(t, log, "PodTemplateSpec", log)
	assert.Contains(t, log, "spec.template cannot be changed", log)
	assert.Contains(t, log, "kubectl delete configmap job -n default", log)
	assert.Empty(t, cluster.deletes(), "apply never deletes it itself")
}

// A new StatefulSet with other disks starts on empty ones, so the line must
// not carry the command that deletes the old one.
func TestFixedFieldLine_TheDisksOfAStatefulSetAreNeverDeletedOnAdvice(t *testing.T) {
	for _, fixed := range []string{"spec.volumeClaimTemplates", "spec.volumeClaimTemplates[0].spec", "spec"} {
		line := fixedFieldLine("StatefulSet", "shop", "shop-db", fixed, "statefulset.apps")
		assert.NotContains(t, line, "kubectl delete", line)
		assert.Contains(t, line, "empty disk", line)
		assert.Contains(t, line, "Move to catalog 5", line)
	}
	assert.Contains(t, fixedFieldLine("StatefulSet", "shop", "shop-db", "spec.selector", "statefulset.apps"),
		"kubectl delete statefulset.apps shop-db -n shop", "the disks stay the same")
}

func TestExecute_PruneNamesWhatItRemovedAndTheClosingLineCountsIt(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	keep := renderedConfigMap("keep")
	keep.SetResourceVersion("1")
	cluster := newApplyCluster(cliOwnedInstance("demo", "default", "keep", "old", "gone"), keep, renderedConfigMap("old"))
	cluster.dyn.PrependReactor("patch", "configmaps", returning(keep))

	stdout := captureStdout(t, func() {
		require.NoError(t, Execute(context.Background(), cluster.request(Options{}, "keep")))
	})

	log := logBuf.String()
	assert.Equal(t, 1, countLines(log, "ConfigMap/default/old"), log)
	assert.Contains(t, log, "pruned", log)
	assert.NotContains(t, log, "ConfigMap/default/gone", "an object that was gone already was not removed")
	assert.NotContains(t, stdout, "up to date", "the apply removed something")
	assert.Contains(t, stdout, "applied (1 stale resource(s) pruned)")
}

func TestExecute_EmptyRenderWithForceHasAClosingLine(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newApplyCluster(cliOwnedInstance("demo", "default", "old"), renderedConfigMap("old"))

	stdout := captureStdout(t, func() {
		require.NoError(t, Execute(context.Background(), cluster.request(Options{Force: true})))
	})

	assert.Contains(t, stdout, "applied: the instance has no resources (1 stale resource(s) pruned)")
}

func TestExecute_DryRunSpeaksOfWhatWouldHappen(t *testing.T) {
	logBuf := captureLog(t)
	cluster := newApplyCluster(cliOwnedInstance("demo", "default", "old"), renderedConfigMap("old"))

	require.NoError(t, Execute(context.Background(), cluster.request(Options{DryRun: true}, "one")))

	log := logBuf.String()
	assert.Contains(t, log, "would create", log)
	assert.Contains(t, log, "dry run complete: 1 resources would be applied, 1 would be pruned", log)
}

func TestExecute_NoPruneKeepsTheSkippedObjectsInTheRecord(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster(cliOwnedInstance("demo", "default", "keep", "old", "gone"),
		renderedConfigMap("keep"), renderedConfigMap("old"))

	require.NoError(t, Execute(context.Background(), cluster.request(Options{NoPrune: true}, "keep")))

	assert.Empty(t, cluster.deletes())
	entries, written := cluster.writtenInventory(t)
	require.True(t, written)
	assert.ElementsMatch(t, []string{"keep", "old"}, entryNames(entries), "what is gone already leaves the record")
	assert.Contains(t, logBuf.String(), "--no-prune", logBuf.String())
}

// returning answers a patch with obj, so that the apply reads as unchanged.
func returning(obj *unstructured.Unstructured) k8stesting.ReactionFunc {
	return func(k8stesting.Action) (bool, runtime.Object, error) { return true, obj.DeepCopy(), nil }
}
