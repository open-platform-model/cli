package kubernetes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
)

func clusterObject(apiVersion, kind, namespace, name string) *unstructured.Unstructured {
	meta := map[string]any{"name": name}
	if namespace != "" {
		meta["namespace"] = namespace
	}
	return &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": kind, "metadata": meta}}
}

// dryRunCluster answers every apply patch with what answer says, and fails
// the test on a patch that is not a dry run.
func dryRunCluster(t *testing.T, answer func(name string, sent *unstructured.Unstructured) (*unstructured.Unstructured, error), objs ...runtime.Object) (*Client, *atomic.Int64) {
	t.Helper()
	fake := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), objs...)
	var patches atomic.Int64
	fake.PrependReactor("patch", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		patch := action.(k8stesting.PatchActionImpl)
		assert.NotEmpty(t, patch.PatchOptions.DryRun, "the preflight only dry runs")
		patches.Add(1)
		sent := &unstructured.Unstructured{}
		assert.NoError(t, json.Unmarshal(patch.GetPatch(), &sent.Object))
		if answer == nil {
			return true, sent, nil
		}
		out, err := answer(patch.GetName(), sent)
		if out == nil {
			return true, nil, err
		}
		return true, out, err
	})
	return &Client{Dynamic: fake, Resources: kubetest.Resources()}, &patches
}

func refusedNames(r *ApplyResult) []string {
	names := make([]string, 0, len(r.Errors))
	for i := range r.Errors {
		names = append(names, r.Errors[i].Name)
	}
	return names
}

func TestPreflight_ReturnsEveryRefusedObject(t *testing.T) {
	client, _ := dryRunCluster(t, func(name string, sent *unstructured.Unstructured) (*unstructured.Unstructured, error) {
		switch name {
		case "new-denied":
			return nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, name, errors.New("policy"))
		case "new-invalid":
			return nil, apierrors.NewInvalid(schema.GroupKind{Kind: "ConfigMap"}, name,
				field.ErrorList{field.Invalid(field.NewPath("data"), "x", "bad key")})
		case "new-policy":
			// As the ValidatingAdmissionPolicy dispatcher of the API server
			// builds it: a Forbidden with the reason and code of Invalid and
			// one cause that holds only the message.
			denied := apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, name, errors.New("denied request"))
			denied.ErrStatus.Reason = metav1.StatusReasonInvalid
			denied.ErrStatus.Code = http.StatusUnprocessableEntity
			denied.ErrStatus.Details.Causes = append(denied.ErrStatus.Details.Causes, metav1.StatusCause{Message: "denied request"})
			return nil, denied
		case "bad":
			return nil, apierrors.NewInvalid(schema.GroupKind{Kind: "ConfigMap"}, name, nil)
		case "denied":
			return nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, name, errors.New("policy"))
		case "no-namespace":
			return nil, apierrors.NewNotFound(schema.GroupResource{Resource: "namespaces"}, "gone")
		case "webhook":
			return nil, apierrors.NewBadRequest(`admission webhook "x" does not support dry run`)
		case "down":
			return nil, apierrors.NewInternalError(errors.New("failed calling webhook"))
		}
		return sent, nil
	}, clusterObject("v1", "ConfigMap", "apps", "denied"), clusterObject("v1", "ConfigMap", "apps", "bad"))
	objs := make([]*unstructured.Unstructured, 0, 9)
	for _, name := range []string{"ok", "bad", "denied", "no-namespace", "webhook", "down", "new-denied", "new-invalid", "new-policy"} {
		objs = append(objs, clusterObject("v1", "ConfigMap", "apps", name))
	}

	refused, sent, err := Preflight(context.Background(), client, objs, ApplyOptions{})

	require.NoError(t, err)
	assert.Equal(t, 9, sent)
	// An admission denial of an object that does not exist yet may be cured
	// by an earlier object of the apply; a validation error may not.
	// An answer that says nothing about the object, "down", is reported as
	// such and not as a refusal.
	assert.ElementsMatch(t, []string{"bad", "denied", "no-namespace", "new-invalid", "down"}, refusedNames(refused))
	for i := range refused.Errors {
		assert.Equal(t, refused.Errors[i].Name == "down", refused.Errors[i].Unanswered, refused.Errors[i].Name)
	}
}

func TestPreflight_AMissingRightIsNoVerdict(t *testing.T) {
	forbidden := func(name string, _ *unstructured.Unstructured) (*unstructured.Unstructured, error) {
		return nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, name, errors.New("RBAC"))
	}
	for allowed, want := range map[bool]int{false: 0, true: 1} {
		client, _ := dryRunCluster(t, forbidden)
		clientset := k8sfake.NewClientset()
		clientset.PrependReactor("create", "selfsubjectaccessreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, &authorizationv1.SelfSubjectAccessReview{Status: authorizationv1.SubjectAccessReviewStatus{Allowed: allowed}}, nil
		})
		client.Clientset = clientset
		require.NoError(t, client.Dynamic.(*dynamicfake.FakeDynamicClient).Tracker().Add(clusterObject("v1", "ConfigMap", "apps", "c")))

		refused, _, err := Preflight(context.Background(), client, []*unstructured.Unstructured{clusterObject("v1", "ConfigMap", "apps", "c")}, ApplyOptions{})

		require.NoError(t, err)
		assert.Len(t, refused.Errors, want, "may patch: %v", allowed)
	}
}

// Objects that come with their definition or their namespace are not asked
// about.
func TestPreflight_SkipsWhatItCannotJudge(t *testing.T) {
	client, _ := dryRunCluster(t, func(name string, sent *unstructured.Unstructured) (*unstructured.Unstructured, error) {
		if sent.GetKind() == "Foo" || name == "inside" || name == "created" {
			return nil, apierrors.NewInvalid(schema.GroupKind{Kind: sent.GetKind()}, name, nil)
		}
		return sent, nil
	})
	crd := clusterObject("apiextensions.k8s.io/v1", "CustomResourceDefinition", "", "foos.example.com")
	crd.Object["spec"] = map[string]any{"group": "example.com", "names": map[string]any{"kind": "Foo"}}
	objs := []*unstructured.Unstructured{
		crd, clusterObject("example.com/v1", "Foo", "apps", "f"),
		clusterObject("v1", "Namespace", "", "fresh"), clusterObject("v1", "ConfigMap", "fresh", "inside"),
		clusterObject("v1", "ConfigMap", "made", "created"),
	}

	refused, sent, err := Preflight(context.Background(), client, objs, ApplyOptions{NewNamespaces: []string{"made"}})

	require.NoError(t, err)
	assert.Empty(t, refusedNames(refused))
	assert.Equal(t, 2, sent, "the definition and the namespace")
}

// One request for each object: 200 objects cost 200 dry runs.
func TestPreflight_ManyObjects(t *testing.T) {
	client, patches := dryRunCluster(t, nil)
	objs := make([]*unstructured.Unstructured, 0, 200)
	for i := range 200 {
		objs = append(objs, clusterObject("v1", "ConfigMap", "apps", fmt.Sprintf("c%03d", i)))
	}
	start := time.Now()

	_, sent, err := Preflight(context.Background(), client, objs, ApplyOptions{})

	require.NoError(t, err)
	assert.Equal(t, 200, sent)
	assert.EqualValues(t, 200, patches.Load())
	assert.Len(t, client.Dynamic.(*dynamicfake.FakeDynamicClient).Actions(), 400, "one read and one dry run for each")
	t.Logf("200 objects in %s", time.Since(start))
}

func secret(data map[string]any) *unstructured.Unstructured {
	s := clusterObject("v1", "Secret", "apps", "s")
	s.Object["data"] = data
	return s
}

// The diff is against what the dry run would store: a removed field and a
// removed Secret key show, and no value of a Secret is printed.
func TestDiff_ComparesWithTheDryRun(t *testing.T) {
	live := clusterObject("v1", "ConfigMap", "apps", "c")
	live.Object["data"] = map[string]any{"x": "1", "gone": "old"}
	liveSecret := secret(map[string]any{"password": "b2xk", "token": "dG9r", "kept": "a2VwdA=="})
	client, _ := dryRunCluster(t, func(name string, sent *unstructured.Unstructured) (*unstructured.Unstructured, error) {
		return sent, nil
	}, live, liveSecret)
	rendered := clusterObject("v1", "ConfigMap", "apps", "c")
	rendered.Object["data"] = map[string]any{"x": "1", "new": "2"}
	renderedSecret := secret(map[string]any{"token": "bmV3", "kept": "a2VwdA=="})

	result, err := Diff(context.Background(), client, []*unstructured.Unstructured{rendered, renderedSecret}, "i",
		NewComparer(), DiffOptions{FieldManager: "opm-cli"})

	require.NoError(t, err)
	require.Equal(t, 2, result.Modified)
	assert.Contains(t, result.Resources[0].Diff, "gone")
	assert.Contains(t, result.Resources[0].Diff, "new")
	secretDiff := result.Resources[1].Diff
	assert.Contains(t, secretDiff, "password")
	assert.Contains(t, secretDiff, "token")
	for _, value := range []string{"b2xk", "dG9r", "bmV3", "a2VwdA=="} {
		assert.NotContains(t, secretDiff, value)
	}
}

// What the server writes for the render is no difference: the dry run holds
// it on both sides.
func TestDiff_ServerDefaultsAreNoDifference(t *testing.T) {
	live := clusterObject("v1", "ConfigMap", "apps", "c")
	live.Object["data"] = map[string]any{"size": "1Gi"}
	client, _ := dryRunCluster(t, func(string, *unstructured.Unstructured) (*unstructured.Unstructured, error) {
		return live.DeepCopy(), nil
	}, live)
	rendered := clusterObject("v1", "ConfigMap", "apps", "c")
	rendered.Object["data"] = map[string]any{"size": "1024Mi"}

	result, err := Diff(context.Background(), client, []*unstructured.Unstructured{rendered}, "i", NewComparer(), DiffOptions{FieldManager: "opm-cli"})

	require.NoError(t, err)
	assert.True(t, result.IsEmpty())
}

func TestDiff_WithoutTheRightToDryRunItFallsBack(t *testing.T) {
	live := clusterObject("v1", "ConfigMap", "apps", "c")
	live.Object["data"] = map[string]any{"x": "1"}
	client, _ := dryRunCluster(t, func(name string, _ *unstructured.Unstructured) (*unstructured.Unstructured, error) {
		return nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, name, errors.New("RBAC"))
	}, live)
	clientset := k8sfake.NewClientset()
	clientset.PrependReactor("create", "selfsubjectaccessreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, &authorizationv1.SelfSubjectAccessReview{}, nil
	})
	client.Clientset = clientset
	rendered := clusterObject("v1", "ConfigMap", "apps", "c")
	rendered.Object["data"] = map[string]any{"x": "2"}

	result, err := Diff(context.Background(), client, []*unstructured.Unstructured{rendered}, "i", NewComparer(), DiffOptions{FieldManager: "opm-cli"})

	require.NoError(t, err)
	assert.True(t, result.NoDryRun)
	require.Equal(t, 1, result.Modified)
	assert.True(t, strings.Contains(result.Resources[0].Diff, "x"), result.Resources[0].Diff)
}

func job(conditions []any, extra func(*unstructured.Unstructured)) *unstructured.Unstructured {
	j := clusterObject("batch/v1", "Job", "apps", "migrate")
	j.SetUID("u1")
	j.SetLabels(map[string]string{"app.kubernetes.io/managed-by": "opm-cli", "module-instance.opmodel.dev/uuid": "me"})
	j.Object["status"] = map[string]any{"conditions": conditions}
	if extra != nil {
		extra(j)
	}
	return j
}

func TestJudgeReplacement(t *testing.T) {
	complete := []any{map[string]any{"type": "Complete", "status": "True"}}
	failed := []any{map[string]any{"type": "Failed", "status": "True"}}
	cases := map[string]struct {
		live *unstructured.Unstructured
		want Replaceable
	}{
		"complete":    {job(complete, nil), ReplaceFinished},
		"failed":      {job(failed, nil), ReplaceFinished},
		"running":     {job(nil, nil), ReplaceRunning},
		"not decided": {job([]any{map[string]any{"type": "Complete", "status": "Unknown"}}, nil), ReplaceRunning},
		"suspended": {job(complete, func(j *unstructured.Unstructured) {
			j.Object["spec"] = map[string]any{"suspend": true}
		}), ReplaceRunning},
		"adopted": {job(complete, func(j *unstructured.Unstructured) {
			j.SetAnnotations(map[string]string{"opmodel.dev/adopt": "me"})
		}), ReplaceNever},
		"another instance": {job(complete, func(j *unstructured.Unstructured) {
			j.SetLabels(map[string]string{"app.kubernetes.io/managed-by": "opm-cli", "module-instance.opmodel.dev/uuid": "you"})
		}), ReplaceNever},
		"not OPM's": {job(complete, func(j *unstructured.Unstructured) { j.SetLabels(nil) }), ReplaceNever},
		"the earlier identity": {job(complete, func(j *unstructured.Unstructured) {
			j.SetLabels(map[string]string{"app.kubernetes.io/managed-by": "opm-cli", "module-instance.opmodel.dev/uuid": "before"})
		}), ReplaceFinished},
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

// What is in a namespace that the apply changes is not asked about: a policy
// may judge it by a label the apply sets.
func TestPreflight_SkipsAChangedNamespace(t *testing.T) {
	live := clusterObject("v1", "Namespace", "", "apps")
	client, _ := dryRunCluster(t, func(_ string, sent *unstructured.Unstructured) (*unstructured.Unstructured, error) {
		if sent.GetKind() == "ConfigMap" {
			return nil, apierrors.NewInvalid(schema.GroupKind{Kind: "ConfigMap"}, sent.GetName(), nil)
		}
		return sent, nil
	}, live)
	namespace := clusterObject("v1", "Namespace", "", "apps")
	namespace.SetLabels(map[string]string{"policy": "open"})

	refused, sent, err := Preflight(context.Background(), client,
		[]*unstructured.Unstructured{namespace, clusterObject("v1", "ConfigMap", "apps", "c")}, ApplyOptions{})

	require.NoError(t, err)
	assert.Empty(t, refusedNames(refused))
	assert.Equal(t, 1, sent)
}

// The delete before a replace holds only for the Job as it was read.
func TestDeleteForReplace_SendsThePreconditions(t *testing.T) {
	live := job(nil, nil)
	live.SetResourceVersion("42")
	fake := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), live)
	client := &Client{Dynamic: fake, Resources: kubetest.Resources()}

	require.NoError(t, DeleteForReplace(context.Background(), client, live, time.Second))

	var options []metav1.DeleteOptions
	for _, a := range fake.Actions() {
		if d, ok := a.(k8stesting.DeleteActionImpl); ok {
			options = append(options, d.DeleteOptions)
		}
	}
	require.Len(t, options, 1)
	require.NotNil(t, options[0].Preconditions)
	assert.EqualValues(t, "u1", *options[0].Preconditions.UID)
	assert.Equal(t, "42", *options[0].Preconditions.ResourceVersion)
	require.NotNil(t, options[0].PropagationPolicy)
	assert.Equal(t, metav1.DeletePropagationForeground, *options[0].PropagationPolicy)
}
