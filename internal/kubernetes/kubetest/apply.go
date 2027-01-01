package kubetest

import (
	"encoding/json"
	"maps"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
)

// KeepsAnnotations answers a server-side apply, which the fake dynamic client
// cannot serve, the way the API server does for annotations: one that the
// live object has and the sent one does not name stays. It stores nothing.
func KeepsAnnotations(tracker k8stesting.ObjectTracker) k8stesting.ReactionFunc {
	return func(action k8stesting.Action) (bool, runtime.Object, error) {
		patch, ok := action.(k8stesting.PatchAction)
		if !ok {
			return false, nil, nil
		}
		stored := &unstructured.Unstructured{}
		if err := json.Unmarshal(patch.GetPatch(), stored); err != nil {
			return true, nil, err
		}
		live, err := tracker.Get(patch.GetResource(), patch.GetNamespace(), patch.GetName())
		if apierrors.IsNotFound(err) {
			return true, stored, nil
		}
		if err != nil {
			return true, nil, err
		}
		if before, ok := live.(*unstructured.Unstructured); ok {
			annotations := map[string]string{}
			maps.Copy(annotations, before.GetAnnotations())
			maps.Copy(annotations, stored.GetAnnotations())
			if len(annotations) > 0 {
				stored.SetAnnotations(annotations)
			}
		}
		return true, stored, nil
	}
}
