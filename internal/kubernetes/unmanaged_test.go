package kubernetes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
)

func TestLeftAlone_Wording(t *testing.T) {
	left := LeftAlone{
		Kind: "Deployment", Namespace: "shop", Name: "web",
		Fields:  []string{".spec.replicas", ".spec.paused"},
		Ignored: []string{".spec.replica"},
	}

	assert.Equal(t, []string{
		"Deployment/web: leaves .spec.replicas alone (opmodel.dev/unmanaged-fields)",
		"Deployment/web: leaves .spec.paused alone (opmodel.dev/unmanaged-fields)",
	}, left.Lines())
	assert.Equal(t, []string{
		`Deployment/web: opmodel.dev/unmanaged-fields holds ".spec.replica", which names no field that OPM can leave alone`,
	}, left.Warnings())

	none := LeftAlone{Kind: "Deployment", Namespace: "shop", Name: "web"}
	assert.Empty(t, none.Lines())
	assert.Empty(t, none.Warnings())
}

// scaledWeb is a Deployment whose annotation names the lines.
func scaledWeb(replicas int64, image string, lines ...string) *unstructured.Unstructured {
	obj := clusterObject("apps/v1", "Deployment", "apps", "web")
	obj.Object["spec"] = map[string]any{"replicas": replicas, "template": map[string]any{"spec": map[string]any{
		"containers": []any{map[string]any{"name": "web", "image": image}},
	}}}
	if len(lines) > 0 {
		obj.SetAnnotations(map[string]string{opmlabels.AnnotationUnmanagedFields: strings.Join(lines, "\n")})
	}
	return obj
}

// heldBy is obj with replicas that manager holds.
func heldBy(obj *unstructured.Unstructured, manager string) *unstructured.Unstructured {
	replicas := managedEntry(manager, `{"f:spec":{"f:replicas":{}}}`)
	replicas.Operation, replicas.APIVersion = metav1.ManagedFieldsOperationUpdate, "apps/v1"
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{replicas})
	return obj
}

// overlay is live with the fields of sent, which is what an apply stores where
// it removes nothing.
func overlay(live, sent map[string]any) map[string]any {
	out := maps.Clone(live)
	for key, value := range sent {
		below, isMap := value.(map[string]any)
		have, hadMap := out[key].(map[string]any)
		if isMap && hadMap {
			out[key] = overlay(have, below)
			continue
		}
		out[key] = value
	}
	return out
}

// How the cluster answers the dry run of the diff.
const (
	dryRunWorks   = "a dry run"
	dryRunDenied  = "no right to a dry run"
	dryRunNoReply = "no answer to the dry run"
)

// diffWeb is the diff of rendered over live, which has to be an object of the
// same name.
func diffWeb(t *testing.T, answer string, live, rendered *unstructured.Unstructured, opts DiffOptions) *DiffResult {
	t.Helper()
	client, _ := dryRunCluster(t, func(name string, sent *unstructured.Unstructured) (*unstructured.Unstructured, error) {
		switch answer {
		case dryRunDenied:
			return nil, apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, name, errors.New("RBAC"))
		case dryRunNoReply:
			return nil, apierrors.NewInternalError(errors.New("etcd leader changed"))
		}
		return &unstructured.Unstructured{Object: overlay(live.DeepCopy().Object, sent.Object)}, nil
	}, live.DeepCopy())
	clientset := k8sfake.NewClientset()
	clientset.PrependReactor("create", "selfsubjectaccessreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, &authorizationv1.SelfSubjectAccessReview{Status: authorizationv1.SubjectAccessReviewStatus{Allowed: answer != dryRunDenied}}, nil
	})
	client.Clientset = clientset

	opts.FieldManager = opmlabels.ManagedByCLI
	result, err := Diff(t.Context(), client, []*unstructured.Unstructured{rendered}, "shop", NewComparer(), opts)
	require.NoError(t, err)
	require.Empty(t, result.Errors)
	require.Len(t, result.Resources, 1)
	return result
}

// The diff compares with what the apply sends, whoever holds the field and
// whether or not the cluster answers a dry run.
func TestDiff_LeavesTheNamedFieldsAlone(t *testing.T) {
	const line = ".spec.replicas"
	onReplicas := []LeftAlone{{Kind: "Deployment", Namespace: "apps", Name: "web", Fields: []string{line}}}
	for _, answer := range []string{dryRunWorks, dryRunDenied, dryRunNoReply} {
		for _, holder := range []string{"kubectl-edit", "kube-controller-manager"} {
			t.Run(answer+", held by "+holder, func(t *testing.T) {
				live := heldBy(scaledWeb(5, "shop:1", line), holder)

				only := diffWeb(t, answer, live, scaledWeb(2, "shop:1", line), DiffOptions{})
				assert.True(t, only.IsEmpty(), only.Resources[0].Diff)
				assert.Equal(t, 1, only.Unchanged)
				assert.Equal(t, onReplicas, only.LeftAlone)

				both := diffWeb(t, answer, live, scaledWeb(2, "shop:2", line), DiffOptions{})
				assert.Equal(t, 1, both.Modified)
				assert.Contains(t, both.Resources[0].Diff, "shop:2")
				assert.NotContains(t, both.Resources[0].Diff, "replicas")
				assert.Equal(t, onReplicas, both.LeftAlone)
			})
		}
	}
}

func TestDiff_NamesOnlyWhatThereIsToName(t *testing.T) {
	for name, tc := range map[string]struct {
		live, rendered *unstructured.Unstructured
		opts           DiffOptions
		modified       int
		want           []LeftAlone
	}{
		"a typing error": {
			live: scaledWeb(5, "shop:1", ".spec.replica"), rendered: scaledWeb(2, "shop:1", ".spec.replica"), modified: 1,
			want: []LeftAlone{{Kind: "Deployment", Namespace: "apps", Name: "web", Ignored: []string{".spec.replica"}}},
		},
		"a typing error and no difference": {
			live: scaledWeb(2, "shop:1", ".spec.replica"), rendered: scaledWeb(2, "shop:1", ".spec.replica"),
			want: []LeftAlone{{Kind: "Deployment", Namespace: "apps", Name: "web", Ignored: []string{".spec.replica"}}},
		},
		"the value of the module": {
			live: scaledWeb(2, "shop:1", ".spec.replicas"), rendered: scaledWeb(2, "shop:1", ".spec.replicas"),
		},
		"no annotation": {
			live: scaledWeb(5, "shop:1"), rendered: scaledWeb(2, "shop:1"), modified: 1,
		},
		"an apply that does not know the annotation": {
			live: scaledWeb(5, "shop:1", ".spec.replicas"), rendered: scaledWeb(2, "shop:1", ".spec.replicas"), modified: 1,
			opts: DiffOptions{IgnoresUnmanaged: func() bool { return true }},
		},
	} {
		t.Run(name, func(t *testing.T) {
			result := diffWeb(t, dryRunWorks, tc.live, tc.rendered, tc.opts)

			assert.Equal(t, tc.modified, result.Modified)
			assert.Equal(t, 1-tc.modified, result.Unchanged)
			if tc.want == nil {
				assert.Empty(t, result.LeftAlone)
			} else {
				assert.Equal(t, tc.want, result.LeftAlone)
			}
			if tc.modified == 1 {
				assert.Contains(t, result.Resources[0].Diff, "replicas")
			}
		})
	}
}

// The apply removes a key of a Secret itself when the module drops it. It
// keeps one that the annotation names.
func TestApplyOne_KeepsANamedKeyThatTheModuleDropped(t *testing.T) {
	live := secret(map[string]any{"new": "bg==", "password": "b2xk", "gone": "Z29uZQ=="})
	live.SetResourceVersion("7")
	live.SetAnnotations(map[string]string{opmlabels.AnnotationUnmanagedFields: ".data.password"})
	live.SetManagedFields([]metav1.ManagedFieldsEntry{
		managedEntry("opm-cli", `{"f:stringData":{"f:new":{},"f:password":{},"f:gone":{}}}`),
		managedEntry("kubectl-annotate", `{"f:metadata":{"f:annotations":{"f:opmodel.dev/unmanaged-fields":{}}}}`),
	})
	client, sent := transitionCluster(live)
	client.Resources = kubetest.Resources()

	_, err := ApplyOne(t.Context(), client, secret(map[string]any{"new": "bg=="}), ApplyOptions{})

	require.NoError(t, err)
	require.Len(t, *sent, 2)
	assert.Contains(t, (*sent)[0], `{"data":{"gone":null}`, "only the key that nobody names")
	assert.Contains(t, (*sent)[1], `"password":"b2xk"`)
}

// turnCluster answers the reads of the objects with what fails says for the
// read, counted from 1 for each object, and with live where that is nil. It
// records the objects that are sent.
type turnCluster struct {
	client *Client
	sent   map[string]*unstructured.Unstructured
	reads  map[string]int
}

func newTurnCluster(t *testing.T, live map[string]*unstructured.Unstructured, fails func(name string, read int) error) *turnCluster {
	t.Helper()
	c := &turnCluster{sent: map[string]*unstructured.Unstructured{}, reads: map[string]int{}}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	dyn.PrependReactor("get", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		name := action.(k8stesting.GetAction).GetName()
		c.reads[name]++
		if err := fails(name, c.reads[name]); err != nil {
			return true, nil, err
		}
		if live[name] == nil {
			return true, nil, apierrors.NewNotFound(action.GetResource().GroupResource(), name)
		}
		return true, live[name].DeepCopy(), nil
	})
	dyn.PrependReactor("patch", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		patch := action.(k8stesting.PatchAction)
		sent := &unstructured.Unstructured{}
		if err := json.Unmarshal(patch.GetPatch(), &sent.Object); err != nil {
			return true, nil, err
		}
		c.sent[patch.GetName()] = sent
		return true, sent.DeepCopy(), nil
	})
	c.client = &Client{Dynamic: dyn, Resources: kubetest.Resources()}
	return c
}

// apply runs Apply and returns how long it
// took.
func (c *turnCluster) apply(ctx context.Context, t *testing.T, opts ApplyOptions, objs ...*unstructured.Unstructured) (*ApplyResult, time.Duration, error) {
	t.Helper()
	var log bytes.Buffer
	output.SetLogWriter(&log)
	defer output.SetLogWriter(os.Stderr)
	start := time.Now()
	result, err := Apply(ctx, c.client, objs, "shop", opts)
	return result, time.Since(start), err
}

var readFailures = map[string]error{
	"an internal error": apierrors.NewInternalError(errors.New("etcd leader changed")),
	"too many requests": apierrors.NewTooManyRequests("slow down", 0),
	"no response":       &UnreachableError{Server: "https://shop", Err: errors.New("connection refused")},
}

// A read without an answer is tried again after a quarter, a half, one and two
// seconds, and what it then shows counts.
func TestApply_ReadsAnObjectAgain(t *testing.T) {
	for name, failure := range readFailures {
		for failed, want := range map[int]time.Duration{
			0: 0, 1: 250 * time.Millisecond, 2: 750 * time.Millisecond, 3: 1750 * time.Millisecond, 4: 3750 * time.Millisecond,
		} {
			t.Run(fmt.Sprintf("%s, %d times", name, failed), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					live := heldBy(scaledWeb(5, "shop:1", ".spec.replicas"), "kubectl-edit")
					cluster := newTurnCluster(t, map[string]*unstructured.Unstructured{"web": live}, func(_ string, read int) error {
						if read <= failed {
							return failure
						}
						return nil
					})

					result, took, err := cluster.apply(t.Context(), t, ApplyOptions{}, scaledWeb(2, "shop:2", ".spec.replicas"))

					require.NoError(t, err)
					assert.Empty(t, result.Errors)
					assert.Equal(t, 1, result.Applied)
					assert.Equal(t, want, took)
					replicas, _, err := unstructured.NestedFieldNoCopy(cluster.sent["web"].Object, "spec", "replicas")
					require.NoError(t, err)
					assert.EqualValues(t, 5, replicas, "the named field")
				})
			})
		}
	}
}

// An object that stays without an answer is not sent, in a dry run neither,
// and the others are.
func TestApply_LeavesOutAnObjectThatCannotBeRead(t *testing.T) {
	forbidden := apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, "b", errors.New("no access"))
	failures := maps.Clone(readFailures)
	failures["a refusal"] = forbidden
	for name, failure := range failures {
		for _, dryRun := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, dry run %t", name, dryRun), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					cluster := newTurnCluster(t, nil, func(name string, _ int) error {
						if name == "b" {
							return failure
						}
						return nil
					})

					result, took, err := cluster.apply(t.Context(), t, ApplyOptions{DryRun: dryRun},
						diffConfigMap("a"), diffConfigMap("b"), diffConfigMap("c"))

					require.NoError(t, err)
					assert.NotContains(t, cluster.sent, "b")
					assert.Contains(t, cluster.sent, "a")
					assert.Contains(t, cluster.sent, "c")
					assert.Equal(t, 2, result.Applied)
					assert.Len(t, result.Objects, 2, "what the caller records")
					require.Equal(t, []string{"b"}, refusedNames(result))
					require.ErrorIs(t, result.Errors[0].Err, failure)
					assert.Contains(t, result.Errors[0].Err.Error(), "could not be read, so it was not applied: ")
					if apierrors.IsForbidden(failure) {
						assert.Zero(t, took, "a refusal is an answer")
						return
					}
					assert.Equal(t, 3750*time.Millisecond, took)
				})
			})
		}
	}
}

// A cluster that is away does not hold the command for some seconds for each
// object. The definitions, which come first, share the time with the rest.
func TestApply_AllObjectsShareTheWaitingForReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cluster := newTurnCluster(t, nil, func(string, int) error { return readFailures["no response"] })
		objs := make([]*unstructured.Unstructured, 0, 20)
		for i := range 10 {
			objs = append(objs, diffConfigMap(fmt.Sprintf("c%d", i)), clusterObject("v1", "Namespace", "", fmt.Sprintf("n%d", i)))
		}

		result, took, err := cluster.apply(t.Context(), t, ApplyOptions{}, objs...)

		require.NoError(t, err)
		assert.Empty(t, cluster.sent)
		assert.Len(t, result.Errors, len(objs))
		assert.Len(t, cluster.reads, len(objs), "each is read at least once")
		assert.GreaterOrEqual(t, took, 3750*time.Millisecond)
		assert.LessOrEqual(t, took, 10*time.Second)
	})
}

// A cancel ends the waiting, and nothing more is sent.
func TestApply_ACancelEndsTheWaitingForARead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cluster := newTurnCluster(t, nil, func(name string, _ int) error {
			if name == "a" {
				return readFailures["no response"]
			}
			return nil
		})
		ctx, cancel := context.WithTimeout(t.Context(), 1100*time.Millisecond)
		defer cancel()

		_, took, err := cluster.apply(ctx, t, ApplyOptions{}, diffConfigMap("a"), diffConfigMap("b"))

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Empty(t, cluster.sent)
		assert.Equal(t, 1100*time.Millisecond, took)
	})
}

// The diff leaves a mark that was set by hand and the named fields, and warns
// about a wrong value of the module only.
func TestDiff_AMarkAndNamedFieldsOnOneObject(t *testing.T) {
	both := func(replicas int64, keep string) *unstructured.Unstructured {
		obj := scaledWeb(replicas, "shop:1")
		obj.SetAnnotations(map[string]string{opmlabels.AnnotationUnmanagedFields: ".spec.replicas", opmlabels.AnnotationKeep: keep})
		return obj
	}
	live := heldBy(both(5, "true"), "kubectl-edit")

	result := diffWeb(t, dryRunWorks, live, both(2, "False"), DiffOptions{})

	assert.Equal(t, 1, result.Unchanged, result.Resources)
	assert.Equal(t, []LeftAlone{{Kind: "Deployment", Namespace: "apps", Name: "web", Fields: []string{".spec.replicas"}}}, result.LeftAlone)
	assert.Equal(t, []WrongMark{{Kind: "Deployment", Namespace: "apps", Name: "web", Value: "False", InModule: true}}, result.WrongMarks)

	older := func() bool { return true }
	result = diffWeb(t, dryRunWorks, live, both(2, "False"), DiffOptions{IgnoresUnmanaged: older, TakesOffMarks: true})
	assert.Equal(t, 1, result.Modified, "a controller that knows neither writes both")
}
