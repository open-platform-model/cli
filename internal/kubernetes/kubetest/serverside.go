package kubetest

import (
	"encoding/json"
	"strconv"
	"testing"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/managedfields"
	"k8s.io/apimachinery/pkg/util/managedfields/managedfieldstest"
	k8stesting "k8s.io/client-go/testing"
)

// ServerSideApply serves a server-side apply on what tracker holds with the
// field ownership of the API server: a field that only the applying manager
// held and that it no longer sends is removed, and one that another manager
// holds stays. The resourceVersion moves only when the object changes, and a
// dry run stores nothing. Other patches are left to the fake.
func ServerSideApply(tracker k8stesting.ObjectTracker) k8stesting.ReactionFunc {
	return func(action k8stesting.Action) (bool, runtime.Object, error) {
		patch, ok := action.(k8stesting.PatchActionImpl)
		if !ok || patch.GetPatchType() != types.ApplyPatchType {
			return false, nil, nil
		}
		sent := &unstructured.Unstructured{}
		if err := json.Unmarshal(patch.GetPatch(), sent); err != nil {
			return true, nil, err
		}
		gvr, namespace := patch.GetResource(), patch.GetNamespace()
		var live *unstructured.Unstructured
		got, err := tracker.Get(gvr, namespace, patch.GetName())
		if err != nil && !apierrors.IsNotFound(err) {
			return true, nil, err
		}
		if err == nil {
			live, _ = got.(*unstructured.Unstructured) //nolint:errcheck // the dynamic fake holds nothing else
		}
		force := patch.PatchOptions.Force != nil && *patch.PatchOptions.Force
		stored, err := applied(live, sent, patch.PatchOptions.FieldManager, force)
		if err != nil {
			return true, nil, err
		}
		switch {
		case len(patch.PatchOptions.DryRun) > 0:
			return true, stored, nil
		case live == nil:
			stored.SetResourceVersion("1")
			err = tracker.Create(gvr, stored.DeepCopy(), namespace)
		case !equality.Semantic.DeepEqual(untimed(live), untimed(stored)):
			version, _ := strconv.Atoi(live.GetResourceVersion()) //nolint:errcheck // a seeded object has no version
			stored.SetResourceVersion(strconv.Itoa(version + 1))
			err = tracker.Update(gvr, stored.DeepCopy(), namespace)
		}
		return true, stored, err
	}
}

// Applied is live after the forced server-side apply of obj by manager. A nil
// live is an object that does not exist.
func Applied(t testing.TB, live, obj *unstructured.Unstructured, manager string) *unstructured.Unstructured {
	t.Helper()
	stored, err := applied(live, obj, manager, true)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

// Annotated is live after "kubectl annotate --overwrite" with key and value.
func Annotated(t testing.TB, live *unstructured.Unstructured, key, value string) *unstructured.Unstructured {
	t.Helper()
	changed := live.DeepCopy()
	annotations := changed.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[key] = value
	changed.SetAnnotations(annotations)
	stored, err := fieldManager(live).Update(live.DeepCopy(), changed, "kubectl-annotate")
	if err != nil {
		t.Fatal(err)
	}
	return stored.(*unstructured.Unstructured) //nolint:errcheck // what went in comes out
}

func applied(live, obj *unstructured.Unstructured, manager string, force bool) (*unstructured.Unstructured, error) {
	if live == nil {
		live = &unstructured.Unstructured{Object: map[string]any{"apiVersion": obj.GetAPIVersion(), "kind": obj.GetKind()}}
	}
	stored, err := fieldManager(obj).Apply(live.DeepCopy(), obj.DeepCopy(), manager, force)
	if err != nil {
		return nil, err
	}
	return stored.(*unstructured.Unstructured), nil //nolint:errcheck // what went in comes out
}

func fieldManager(obj *unstructured.Unstructured) *managedfields.FieldManager {
	return managedfieldstest.NewFakeFieldManager(managedfields.NewDeducedTypeConverter(), obj.GroupVersionKind())
}

// untimed is the content of obj without what a write that changes nothing may
// change.
func untimed(obj *unstructured.Unstructured) map[string]any {
	out := obj.DeepCopy()
	out.SetResourceVersion("")
	managed := out.GetManagedFields()
	for i := range managed {
		managed[i].Time = nil
	}
	out.SetManagedFields(managed)
	return out.Object
}
