package kubernetes

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
)

const (
	keepKey       = "opmodel.dev/keep"
	theCLI        = "opm-cli"
	theController = "opm-controller"
)

// settings is the ConfigMap "settings" as a module renders it, with one value
// and the keep annotation.
func settings(color, keep string) *unstructured.Unstructured {
	obj := clusterObject("v1", "ConfigMap", "club", "settings")
	obj.Object["data"] = map[string]any{"color": color}
	obj.SetAnnotations(map[string]string{"example.com/color": color})
	if keep != without {
		withKeep(obj, keep)
	}
	return obj
}

// bound is a claim that has its disk, as a module renders it with size.
func bound(size string) *unstructured.Unstructured {
	obj := withKeep(clusterObject("v1", "PersistentVolumeClaim", "club", "photos"), "false")
	obj.Object["spec"] = map[string]any{"resources": map[string]any{"requests": map[string]any{"storage": size}}}
	return obj
}

// servingClient holds live and serves an apply with the field ownership of
// the API server.
func servingClient(live ...*unstructured.Unstructured) (*Client, *dynamicfake.FakeDynamicClient) {
	objs := make([]runtime.Object, 0, len(live))
	for _, o := range live {
		o = o.DeepCopy()
		o.SetResourceVersion("7")
		objs = append(objs, o)
	}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), objs...)
	dyn.PrependReactor("patch", "*", kubetest.ServerSideApply(dyn.Tracker()))
	return &Client{Resources: kubetest.Resources(), Dynamic: dyn}, dyn
}

// inCluster is what the cluster holds of obj.
func inCluster(t *testing.T, dyn *dynamicfake.FakeDynamicClient, obj *unstructured.Unstructured) *unstructured.Unstructured {
	t.Helper()
	got, err := dyn.Tracker().Get(kubetest.GVR(obj), obj.GetNamespace(), obj.GetName())
	require.NoError(t, err)
	return got.(*unstructured.Unstructured)
}

// byHand are live objects whose mark counts as set by hand, for a render of
// settings("red", "false").
func byHand(t *testing.T, value string) map[string]*unstructured.Unstructured {
	t.Helper()
	installed := kubetest.Applied(t, nil, settings("red", "false"), theCLI)
	unrecorded := withKeep(installed.DeepCopy(), value)
	unrecorded.SetManagedFields(nil)
	heldByNobody := withKeep(kubetest.Applied(t, nil, settings("red", without), theCLI), value)
	return map[string]*unstructured.Unstructured{
		"kubectl annotate": kubetest.Annotated(t, installed, keepKey, value),
		"kubectl annotate, applied by the controller before": kubetest.Annotated(t,
			kubetest.Applied(t, nil, settings("red", "false"), theController), keepKey, value),
		"held by a person and by the controller": kubetest.Applied(t,
			kubetest.Applied(t, nil, settings("red", value), "kubectl"), settings("red", value), theController),
		"no managed fields":            unrecorded,
		"managed fields without owner": heldByNobody,
	}
}

// byModule are live objects whose mark only an earlier version of the module
// set.
func byModule(t *testing.T) map[string]*unstructured.Unstructured {
	t.Helper()
	cli := kubetest.Applied(t, nil, settings("red", "true"), theCLI)
	return map[string]*unstructured.Unstructured{
		"the CLI":                               cli,
		"the controller":                        kubetest.Applied(t, nil, settings("red", "true"), theController),
		"both":                                  kubetest.Applied(t, cli, settings("red", "true"), theController),
		"beside another annotation set by hand": kubetest.Annotated(t, cli, "example.com/note", "mine"),
	}
}

// logOf is what do logs.
func logOf(t *testing.T, do func()) string {
	t.Helper()
	var buf bytes.Buffer
	output.SetLogWriter(&buf)
	defer output.SetLogWriter(os.Stderr)
	do()
	return buf.String()
}

func applyOf(t *testing.T, client *Client, obj *unstructured.Unstructured, dryRun bool) *ApplyResult {
	t.Helper()
	result, err := Apply(context.Background(), client, []*unstructured.Unstructured{obj}, "guestbook", ApplyOptions{DryRun: dryRun})
	require.NoError(t, err)
	require.Empty(t, result.Errors)
	return result
}

// Everything but the mark is applied, and a second apply finds nothing to do.
// The caller gets the object back as the module rendered it.
func TestApply_LeavesAMarkSetByHand(t *testing.T) {
	for _, value := range []string{"true", "ture", ""} {
		for name, live := range byHand(t, value) {
			t.Run(name+"/"+value, func(t *testing.T) {
				client, dyn := servingClient(live)
				rendered := settings("blue", "false")

				var first *ApplyResult
				log := logOf(t, func() { first = applyOf(t, client, rendered, false) })

				stored := inCluster(t, dyn, live)
				assert.Equal(t, map[string]any{"color": "blue"}, stored.Object["data"])
				assert.Equal(t, map[string]string{keepKey: value, "example.com/color": "blue"}, stored.GetAnnotations())
				assert.Equal(t, 1, first.Configured)
				assert.NotContains(t, log, keepKey, "nothing is said to be removed")
				assert.Equal(t, settings("blue", "false"), rendered, "the rendered object is not changed")
				assert.Equal(t, []*unstructured.Unstructured{rendered}, first.Objects)

				dyn.ClearActions()
				second := applyOf(t, client, settings("blue", "false"), false)

				assert.Equal(t, stored, inCluster(t, dyn, live))
				assert.Equal(t, 1, second.Unchanged)
				assert.Len(t, dyn.Actions(), 2, "one read and one apply, as for every object")

				var wrong []WrongMark
				if value != "true" {
					wrong = []WrongMark{{Kind: "ConfigMap", Namespace: "club", Name: "settings", Value: value}}
				}
				assert.Equal(t, wrong, first.WrongMarks)
				assert.Equal(t, wrong, second.WrongMarks)
			})
		}
	}
}

// The dry run says what the apply does: nothing where only the mark differs.
func TestApply_ADryRunLeavesAMarkSetByHand(t *testing.T) {
	for _, value := range []string{"true", "ture"} {
		for name, live := range byHand(t, value) {
			t.Run(name+"/"+value, func(t *testing.T) {
				client, dyn := servingClient(live)
				before := inCluster(t, dyn, live).DeepCopy()

				var same, other *ApplyResult
				log := logOf(t, func() {
					same = applyOf(t, client, settings("red", "false"), true)
					other = applyOf(t, client, settings("blue", "false"), true)
				})

				assert.Equal(t, 1, same.Unchanged)
				assert.Equal(t, 1, other.Configured)
				assert.NotContains(t, log, keepKey)
				assert.Equal(t, before, inCluster(t, dyn, live), "nothing is written")
				for _, result := range []*ApplyResult{same, other} {
					if value == "true" {
						assert.Empty(t, result.WrongMarks)
						continue
					}
					assert.Equal(t, []WrongMark{{Kind: "ConfigMap", Namespace: "club", Name: "settings", Value: value}}, result.WrongMarks)
				}
			})
		}
	}
}

// A new version of the module takes off the mark that an earlier one set.
func TestApply_TakesOffTheMarkOfTheModule(t *testing.T) {
	for name, live := range byModule(t) {
		t.Run(name, func(t *testing.T) {
			client, dyn := servingClient(live)

			assert.Equal(t, 1, applyOf(t, client, settings("red", "false"), true).Configured)
			assert.Equal(t, "true", inCluster(t, dyn, live).GetAnnotations()[keepKey], "a dry run writes nothing")

			assert.Equal(t, 1, applyOf(t, client, settings("red", "false"), false).Configured)
			assert.Equal(t, "false", inCluster(t, dyn, live).GetAnnotations()[keepKey])
		})
	}
}

// Once a person took the mark off, the module sets its value again.
func TestApply_AfterThePersonTookTheMarkOff(t *testing.T) {
	marked := byHand(t, "true")["kubectl annotate"]
	client, dyn := servingClient(marked)
	applyOf(t, client, settings("red", "false"), false)
	require.Equal(t, "true", inCluster(t, dyn, marked).GetAnnotations()[keepKey])

	off := kubetest.Annotated(t, inCluster(t, dyn, marked), keepKey, "false")
	require.NoError(t, dyn.Tracker().Update(kubetest.GVR(off), off, "club"))
	applyOf(t, client, settings("red", "false"), false)
	assert.Equal(t, "false", inCluster(t, dyn, marked).GetAnnotations()[keepKey])

	applyOf(t, client, settings("red", "true"), false)
	applyOf(t, client, settings("red", "false"), false)
	assert.Equal(t, "false", inCluster(t, dyn, marked).GetAnnotations()[keepKey], "the mark that the module set in between was its own")
}

// markedClaim is a claim with its disk of 2Gi that a person marked.
func markedClaim(t *testing.T) *unstructured.Unstructured {
	t.Helper()
	live := kubetest.Annotated(t, kubetest.Applied(t, nil, bound("2Gi"), theCLI), keepKey, "true")
	live.Object["status"] = map[string]any{"phase": "Bound"}
	return live
}

// A claim whose size the apply keeps gets both: its size and its mark.
func TestApply_LeavesTheMarkOfAClaimThatKeepsItsSize(t *testing.T) {
	client, dyn := servingClient(markedClaim(t))

	result := applyOf(t, client, bound("1Gi"), false)

	stored := inCluster(t, dyn, bound(""))
	size, _, err := unstructured.NestedString(stored.Object, pvcStoragePath...)
	require.NoError(t, err)
	assert.Equal(t, "2Gi", size)
	assert.Equal(t, "true", stored.GetAnnotations()[keepKey])
	assert.Equal(t, 1, result.Unchanged)
}

// diffModes are the ways a diff learns what an apply would store.
var diffModes = map[string]struct {
	manager string
	denied  bool
}{
	"dry run":         {manager: theCLI},
	"dry run denied":  {manager: theCLI, denied: true},
	"without dry run": {},
}

func diffIn(t *testing.T, mode string, live, rendered *unstructured.Unstructured) *DiffResult {
	t.Helper()
	client, dyn := servingClient(live)
	if diffModes[mode].denied {
		dyn.PrependReactor("patch", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewForbidden(a.GetResource().GroupResource(), "settings", assert.AnError)
		})
		clientset := k8sfake.NewClientset()
		clientset.PrependReactor("create", "selfsubjectaccessreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, &authorizationv1.SelfSubjectAccessReview{}, nil
		})
		client.Clientset = clientset
	}
	result, err := Diff(context.Background(), client, []*unstructured.Unstructured{rendered}, "guestbook", NewComparer(),
		DiffOptions{FieldManager: diffModes[mode].manager})
	require.NoError(t, err)
	require.Empty(t, result.Errors)
	return result
}

func TestDiff_NoChangeOfAMarkSetByHand(t *testing.T) {
	for mode := range diffModes {
		for _, value := range []string{"true", "ture"} {
			for name, live := range byHand(t, value) {
				t.Run(mode+"/"+name+"/"+value, func(t *testing.T) {
					rendered := settings("red", "false")

					same := diffIn(t, mode, live, rendered)
					other := diffIn(t, mode, live, settings("blue", "false"))

					assert.True(t, same.IsEmpty(), "%+v", same.Resources)
					assert.Equal(t, diffModes[mode].denied, same.NoDryRun)
					require.Len(t, same.Resources, 1)
					assert.Empty(t, same.Resources[0].Diff)
					assert.Empty(t, same.Resources[0].Notes)
					assert.Equal(t, settings("red", "false"), rendered, "the rendered object is not changed")

					require.Len(t, other.Resources, 1)
					assert.Contains(t, other.Resources[0].Diff, "blue", "another change is still shown")
					assert.NotContains(t, other.Resources[0].Diff, keepKey)
					assert.Empty(t, other.Resources[0].Notes)

					if value == "true" {
						assert.Empty(t, same.WrongMarks)
						return
					}
					assert.Equal(t, []WrongMark{{Kind: "ConfigMap", Namespace: "club", Name: "settings", Value: value}}, same.WrongMarks,
						"the wrong value stays, so it is reported")
				})
			}
		}
	}
}

func TestDiff_ShowsTheEndOfTheMarkOfTheModule(t *testing.T) {
	for mode := range diffModes {
		for name, live := range byModule(t) {
			t.Run(mode+"/"+name, func(t *testing.T) {
				result := diffIn(t, mode, live, settings("red", "false"))

				require.Equal(t, 1, result.Modified)
				assert.Contains(t, result.Resources[0].Diff, keepKey)
				assert.Contains(t, result.Resources[0].Diff, "false")
			})
		}
	}
}

func TestDiff_NoChangeOfAMarkedClaimThatKeepsItsSize(t *testing.T) {
	result := diffIn(t, "dry run", markedClaim(t), bound("1Gi"))

	assert.True(t, result.IsEmpty(), "%+v", result.Resources)
}

// The check before the first write sends what the apply sends: a namespace
// that only its mark distinguishes does not count as changed, so what is in it
// is checked too.
func TestPreflight_AMarkedNamespaceDoesNotCountAsChanged(t *testing.T) {
	namespace := func(annotations map[string]any) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": settings("red", without).GetNamespace(), "annotations": annotations},
		}}
	}
	rendered := namespace(map[string]any{keepKey: "false"})
	live := kubetest.Annotated(t, kubetest.Applied(t, nil, rendered, theCLI), keepKey, "true")
	client, _ := servingClient(live)

	_, sent, err := Preflight(context.Background(), client, []*unstructured.Unstructured{rendered, settings("red", without)}, ApplyOptions{})

	require.NoError(t, err)
	assert.Equal(t, 2, sent, "the object in the namespace is asked about")
}

// A dry run reports the value of an object that it cannot send.
func TestApply_ADryRunReportsTheValueOfASkippedObject(t *testing.T) {
	client, _ := servingClient()
	obj := settings("red", "ture")

	result, err := Apply(context.Background(), client, []*unstructured.Unstructured{obj}, "guestbook",
		ApplyOptions{DryRun: true, NewNamespaces: []string{obj.GetNamespace()}})

	require.NoError(t, err)
	assert.Equal(t, 1, result.Skipped)
	require.Len(t, result.WrongMarks, 1)
}
