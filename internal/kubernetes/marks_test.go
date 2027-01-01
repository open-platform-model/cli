package kubernetes

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
)

// without is the value of withMark for an object that has no keep annotation.
const without = "(none)"

// withMark is the Secret name in the namespace "club" with the keep annotation
// value.
func withMark(name, value string) *unstructured.Unstructured {
	obj := clusterObject("v1", "Secret", "club", name)
	if value != without {
		withKeep(obj, value)
	}
	return obj
}

// marksClient holds live and answers an apply as the API server does.
func marksClient(live ...*unstructured.Unstructured) (*Client, *dynamicfake.FakeDynamicClient) {
	objs := make([]runtime.Object, 0, len(live))
	for _, o := range live {
		objs = append(objs, o.DeepCopy())
	}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), objs...)
	dyn.PrependReactor("patch", "*", kubetest.KeepsAnnotations(dyn.Tracker()))
	return &Client{Resources: kubetest.Resources(), Dynamic: dyn}, dyn
}

// forbid makes the cluster refuse verb on the Secret name.
func forbid(dyn *dynamicfake.FakeDynamicClient, verb, name string) {
	dyn.PrependReactor(verb, "secrets", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if named, ok := a.(interface{ GetName() string }); !ok || named.GetName() != name {
			return false, nil, nil
		}
		return true, nil, apierrors.NewForbidden(a.GetResource().GroupResource(), name, assert.AnError)
	})
}

// Only the exact words "true" and "false" are allowed. The value is returned
// as it was written, and the objects keep their order.
func TestWrongMarks(t *testing.T) {
	reader := withKeep(clusterObject("rbac.authorization.k8s.io/v1", "ClusterRole", "", "reader"), "1")

	got := WrongMarks([]*unstructured.Unstructured{
		withMark("typo", "ture"), withMark("yes", "true"), withMark("capital", "True"), withMark("no", "false"),
		withMark("space", "false "), withMark("none", without), withMark("empty", ""), reader,
		withMark("control", "tr\x1b[2Jue\n"),
	})

	assert.Equal(t, []WrongMark{
		{Kind: "Secret", Namespace: "club", Name: "typo", Value: "ture"},
		{Kind: "Secret", Namespace: "club", Name: "capital", Value: "True"},
		{Kind: "Secret", Namespace: "club", Name: "space", Value: "false "},
		{Kind: "Secret", Namespace: "club", Name: "empty", Value: ""},
		{Kind: "ClusterRole", Name: "reader", Value: "1"},
		{Kind: "Secret", Namespace: "club", Name: "control", Value: "tr\x1b[2Jue\n"},
	}, got)
}

func TestWrongMarks_Nothing(t *testing.T) {
	assert.Empty(t, WrongMarks(nil))
	assert.Empty(t, WrongMarks([]*unstructured.Unstructured{withMark("yes", "true"), withMark("no", "false"), withMark("none", without)}))
}

// The result of an apply holds the values that the cluster stores: those of
// the render, and those that were set by hand and the render does not name.
// An object that the cluster refused has none, and hides none.
func TestApply_WrongMarksOfTheStoredObjects(t *testing.T) {
	for name, dryRun := range map[string]bool{"apply": false, "dry run": true} {
		t.Run(name, func(t *testing.T) {
			client, dyn := marksClient(withMark("by-hand", "ture"),
				kubetest.Applied(t, nil, withMark("corrected", "ture"), theCLI), withMark("fine", "true"))
			forbid(dyn, "patch", "refused")

			result, err := Apply(context.Background(), client, []*unstructured.Unstructured{
				withMark("rendered", "yes"), withMark("refused", "yes"), withMark("by-hand", without),
				withMark("corrected", "true"), withMark("fine", without), withMark("plain", without),
			}, "demo", ApplyOptions{DryRun: dryRun})

			require.NoError(t, err)
			assert.Len(t, result.Errors, 1)
			assert.Equal(t, 5, result.Applied)
			assert.Equal(t, []WrongMark{
				{Kind: "Secret", Namespace: "club", Name: "rendered", Value: "yes"},
				{Kind: "Secret", Namespace: "club", Name: "by-hand", Value: "ture"},
			}, result.WrongMarks)
		})
	}
}

// The diff tells the value that an apply would store. Without a dry run it is
// the value of the render, and the live one when the render names none.
func TestDiff_WrongMarks(t *testing.T) {
	const absent, byModule, inModule = "(no object)", "set by the module, ", "left out, "
	tests := []struct {
		name           string
		live, rendered string
		want           string
	}{
		{"set by hand", "ture", without, "ture"},
		{inModule + "set by hand, the render sets another", "true", "yes", "yes"},
		{"set by hand, the render corrects it", "ture", "true", "ture"},
		{"set by hand, both are wrong", "ture", "yes", "ture"},
		{byModule + "the render sets it", "true", "yes", "yes"},
		{byModule + "the render corrects it", "ture", "true", ""},
		{byModule + "both are wrong", "ture", "yes", "yes"},
		{"a new object", absent, "yes", "yes"},
		{"a new object without the annotation", absent, without, ""},
		{"allowed", "false", without, ""},
		{"no annotation", without, without, ""},
	}
	modes := map[string]struct {
		manager string
		denied  bool
	}{
		"dry run":         {manager: "opm-cli"},
		"dry run denied":  {manager: "opm-cli", denied: true},
		"without dry run": {},
	}
	for _, tc := range tests {
		for name, mode := range modes {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				live := make([]*unstructured.Unstructured, 0, 1)
				if tc.live != absent {
					obj := withMark("it", tc.live)
					if strings.HasPrefix(tc.name, byModule) {
						obj = kubetest.Applied(t, nil, obj, theCLI)
					}
					live = append(live, obj)
				}
				client, dyn := marksClient(live...)
				if mode.denied {
					forbid(dyn, "patch", "it")
				}

				result, err := Diff(context.Background(), client, []*unstructured.Unstructured{withMark("it", tc.rendered)},
					"demo", NewComparer(), DiffOptions{FieldManager: mode.manager})

				require.NoError(t, err)
				assert.Empty(t, result.Errors)
				if tc.want == "" {
					assert.Empty(t, result.WrongMarks)
					return
				}
				assert.Equal(t, []WrongMark{{Kind: "Secret", Namespace: "club", Name: "it", Value: tc.want, InModule: strings.HasPrefix(tc.name, inModule)}}, result.WrongMarks)
			})
		}
	}
}

// An object that cannot be read has no value to report, and hides none. An
// orphan is not a rendered object.
func TestDiff_WrongMarksBesideAFailedRead(t *testing.T) {
	client, dyn := marksClient(withMark("wrong", "ture"), withMark("denied", "ture"), withMark("orphan", "ture"))
	forbid(dyn, "get", "denied")

	result, err := Diff(context.Background(), client,
		[]*unstructured.Unstructured{withMark("denied", without), withMark("wrong", without)}, "demo", NewComparer(),
		DiffOptions{FieldManager: "opm-cli", InventoryLive: []*unstructured.Unstructured{withMark("orphan", "ture")}})

	require.NoError(t, err)
	assert.Len(t, result.Errors, 1)
	assert.Equal(t, 1, result.Unchanged)
	assert.Equal(t, 1, result.Orphaned)
	assert.Equal(t, []WrongMark{{Kind: "Secret", Namespace: "club", Name: "wrong", Value: "ture"}}, result.WrongMarks)
}
