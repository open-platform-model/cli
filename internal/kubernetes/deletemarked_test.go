package kubernetes

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
)

// withKeep sets the keep annotation of obj to value.
func withKeep(obj *unstructured.Unstructured, value string) *unstructured.Unstructured {
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[opmlabels.AnnotationKeep] = value
	obj.SetAnnotations(annotations)
	return obj
}

// resourceNames is the names of a group of a DeleteResult, in order.
func resourceNames(resources []LeftBehindResource) []string {
	names := make([]string, 0, len(resources))
	for _, r := range resources {
		names = append(names, r.Name)
	}
	return names
}

// deleteIn runs Delete for the instance testInstanceUUID over inv, in a
// cluster that holds live.
func deleteIn(t *testing.T, opts DeleteOptions, inv, live []*unstructured.Unstructured, react ...func(*dynamicfake.FakeDynamicClient)) (*DeleteResult, *dynamicfake.FakeDynamicClient) {
	t.Helper()
	objs := make([]runtime.Object, 0, len(live))
	for _, o := range live {
		objs = append(objs, o.DeepCopy())
	}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), objs...)
	for _, r := range react {
		r(dyn)
	}
	opts.InstanceName, opts.Namespace, opts.InstanceUUID, opts.InventoryRecordExists = "demo", "default", testInstanceUUID, true
	for _, o := range inv {
		opts.InventoryLive = append(opts.InventoryLive, o.DeepCopy())
	}
	result, err := Delete(context.Background(), &Client{Resources: kubetest.Resources(), Dynamic: dyn}, opts)
	require.NoError(t, err)
	return result, dyn
}

// Each tracked object lands in one group of the result, the same in a dry run
// and a real run. A marked object of the instance is in Marked, a claim too,
// with and without DeleteData. The mark is judged after the ownership, so it
// moves no object of somebody else there. The value "false" is no mark, and
// every other value is one.
func TestDelete_MarkedObjectsAreAGroupOfTheirOwn(t *testing.T) {
	object := func(kind string) *unstructured.Unstructured {
		return owned("v1", kind, "it", "default", opmlabels.ManagedByCLI, testInstanceUUID)
	}
	foreign := func(kind string) *unstructured.Unstructured {
		return owned("v1", kind, "it", "default", opmlabels.ManagedByCLI, "uuid-other")
	}
	withoutLabel := func() *unstructured.Unstructured {
		claim := object("PersistentVolumeClaim")
		labels := claim.GetLabels()
		delete(labels, opmlabels.ModuleInstanceName)
		claim.SetLabels(labels)
		return claim
	}
	namespace := makeUnstructured("v1", "Namespace", "it", "")
	setOwnership(namespace, opmlabels.ManagedByCLI, testInstanceUUID)

	const deleted, marked, leftBehind, kept = "deleted", "marked", "left behind", "kept"
	tests := []struct {
		name string
		live *unstructured.Unstructured
		// want without and with DeleteData.
		want, wantDeleteData string
	}{
		{"true", withKeep(object("Secret"), "true"), marked, marked},
		{"a value that is not allowed", withKeep(object("Secret"), "ture"), marked, marked},
		{"True is not allowed either", withKeep(object("Secret"), "True"), marked, marked},
		{"an empty value", withKeep(object("Secret"), ""), marked, marked},
		{"false", withKeep(object("Secret"), "false"), deleted, deleted},
		{"no mark", object("Secret"), deleted, deleted},
		{"claim", withKeep(object("PersistentVolumeClaim"), "true"), marked, marked},
		{"claim with a value that is not allowed", withKeep(object("PersistentVolumeClaim"), "yes"), marked, marked},
		{"claim with false", withKeep(object("PersistentVolumeClaim"), "false"), kept, deleted},
		{"object of another instance", withKeep(foreign("Secret"), "true"), leftBehind, leftBehind},
		{"object that OPM does not manage", withKeep(owned("v1", "Secret", "it", "default", "", ""), "true"), leftBehind, leftBehind},
		{"object another instance adopts", withKeep(adoptedBy(object("Secret"), "uuid-other"), "true"), leftBehind, leftBehind},
		{"claim without the instance label", withKeep(withoutLabel(), "true"), kept, leftBehind},
		{"Namespace", withKeep(namespace, "true"), leftBehind, leftBehind},
	}
	for _, tc := range tests {
		for _, deleteData := range []bool{false, true} {
			for _, dryRun := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/deleteData=%v/dryRun=%v", tc.name, deleteData, dryRun), func(t *testing.T) {
					in := []*unstructured.Unstructured{tc.live}
					result, dyn := deleteIn(t, DeleteOptions{DryRun: dryRun, DeleteData: deleteData}, in, in)

					want := tc.want
					if deleteData {
						want = tc.wantDeleteData
					}
					got := map[string]int{deleted: result.Deleted, marked: len(result.Marked), leftBehind: len(result.LeftBehind), kept: len(result.Kept)}
					wantGroups := map[string]int{deleted: 0, marked: 0, leftBehind: 0, kept: 0}
					wantGroups[want] = 1
					assert.Equal(t, wantGroups, got)
					assert.Empty(t, result.Errors)
					if want == marked && len(result.Marked) == 1 {
						assert.Equal(t, tc.live.GetKind(), result.Marked[0].Kind)
						assert.Equal(t, "default", result.Marked[0].Namespace)
						assert.Equal(t, "it", result.Marked[0].Name)
					}
					if want == deleted && !dryRun {
						assert.Equal(t, []string{"it"}, deletedNames(t, dyn))
					} else {
						assert.Empty(t, deletedNames(t, dyn))
					}
				})
			}
		}
	}
}

// Marked and unmarked objects of one instance: only the unmarked ones go, and
// each object is reported once.
func TestDelete_MarkedBesideUnmarked(t *testing.T) {
	own := func(kind, name string) *unstructured.Unstructured {
		return owned("v1", kind, name, "default", opmlabels.ManagedByCLI, testInstanceUUID)
	}
	all := []*unstructured.Unstructured{
		own("Secret", "goes"), withKeep(own("Secret", "stays"), "true"),
		own("PersistentVolumeClaim", "cache"), withKeep(own("PersistentVolumeClaim", "data"), "true"),
	}

	result, dyn := deleteIn(t, DeleteOptions{}, all, all)
	assert.ElementsMatch(t, []string{"stays", "data"}, resourceNames(result.Marked))
	assert.Equal(t, []string{"cache"}, resourceNames(result.Kept), "only the claim that --delete-data would delete")
	assert.Empty(t, result.LeftBehind)
	assert.Equal(t, []string{"goes"}, deletedNames(t, dyn))

	result, dyn = deleteIn(t, DeleteOptions{DeleteData: true}, all, all)
	assert.ElementsMatch(t, []string{"stays", "data"}, resourceNames(result.Marked))
	assert.Empty(t, result.Kept)
	assert.Empty(t, result.LeftBehind)
	assert.ElementsMatch(t, []string{"goes", "cache"}, deletedNames(t, dyn))
}

// A marked object that still carries the identity the instance had before is
// the instance's own.
func TestDelete_MarkedObjectOfTheEarlierIdentity(t *testing.T) {
	in := []*unstructured.Unstructured{withKeep(owned("v1", "Secret", "stays", "default", opmlabels.ManagedByCLI, "uuid-before"), "true")}

	result, dyn := deleteIn(t, DeleteOptions{PreviousInstanceUUID: "uuid-before"}, in, in)

	assert.Equal(t, []string{"stays"}, resourceNames(result.Marked))
	assert.Empty(t, result.LeftBehind)
	assert.Empty(t, deletedNames(t, dyn))
}

// A mark that is set after the caller read the object, while the question
// waits for its answer, still holds it.
func TestDelete_MarkSetAfterTheFirstRead(t *testing.T) {
	read := owned("v1", "Secret", "stays", "default", opmlabels.ManagedByCLI, testInstanceUUID)

	result, dyn := deleteIn(t, DeleteOptions{}, []*unstructured.Unstructured{read},
		[]*unstructured.Unstructured{withKeep(read.DeepCopy(), "true")})

	assert.Equal(t, []string{"stays"}, resourceNames(result.Marked))
	assert.Empty(t, deletedNames(t, dyn))
}

// A marked claim whose mark is taken off after the first read is not deleted
// without DeleteData.
func TestDelete_MarkTakenOffAClaimDeletesNoData(t *testing.T) {
	claim := owned("v1", "PersistentVolumeClaim", "data", "default", opmlabels.ManagedByCLI, testInstanceUUID)

	_, dyn := deleteIn(t, DeleteOptions{}, []*unstructured.Unstructured{withKeep(claim.DeepCopy(), "true")},
		[]*unstructured.Unstructured{claim})

	assert.Empty(t, deletedNames(t, dyn))
}

// An account that may not delete one object: that one is the error, and the
// marked one beside it is not.
func TestDelete_MarkedBesideAFailedDelete(t *testing.T) {
	own := func(name string) *unstructured.Unstructured {
		return owned("v1", "Secret", name, "default", opmlabels.ManagedByCLI, testInstanceUUID)
	}
	all := []*unstructured.Unstructured{own("denied"), withKeep(own("stays"), "true")}

	result, _ := deleteIn(t, DeleteOptions{}, all, all, func(dyn *dynamicfake.FakeDynamicClient) {
		dyn.PrependReactor("delete", "secrets", func(a k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewForbidden(a.GetResource().GroupResource(), "denied", errors.New("no RBAC"))
		})
	})

	require.Len(t, result.Errors, 1)
	assert.Equal(t, "denied", result.Errors[0].Name)
	assert.Equal(t, []string{"stays"}, resourceNames(result.Marked))
}

// The mark does not stop the replacement of a finished Job. It moves neither
// a Job that runs nor one of another instance.
func TestJudgeReplacement_MarkedJob(t *testing.T) {
	complete := []any{map[string]any{"type": "Complete", "status": "True"}}
	mark := func(j *unstructured.Unstructured) { withKeep(j, "true") }
	cases := map[string]struct {
		live *unstructured.Unstructured
		want Replaceable
	}{
		"finished": {job(complete, mark), ReplaceFinished},
		"finished, of the earlier identity": {job(complete, func(j *unstructured.Unstructured) {
			mark(j)
			j.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "before"})
		}), ReplaceFinished},
		"running": {job(nil, mark), ReplaceRunning},
		"another instance": {job(complete, func(j *unstructured.Unstructured) {
			mark(j)
			j.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "you"})
		}), ReplaceNever},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			client, _ := dryRunCluster(t, nil, tc.live)
			got, _, err := JudgeReplacement(context.Background(), client, clusterObject("batch/v1", "Job", "apps", "migrate"), "me", "before")
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
