package inventory

import (
	"context"
	"fmt"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// annotationForceProviderDelete asks the controller to delete a provider that
// other instances use.
const annotationForceProviderDelete = "opmodel.dev/force-provider-delete"

// AnnotateForceProviderDelete annotates a ModuleInstance for the controller,
// which reads it when it judges the deletion.
func AnnotateForceProviderDelete(ctx context.Context, client *kubernetes.Client, name, namespace string) error {
	patch := fmt.Sprintf(`{"metadata":{"annotations":{%q:"true"}}}`, annotationForceProviderDelete)
	_, err := client.ResourceClient(ModuleInstanceGVR, namespace).Patch(ctx, name,
		types.MergePatchType, []byte(patch), metav1.PatchOptions{})
	return err
}

// DeleteClaim deletes the TransformerRegistration of a provider instance the
// CLI deletes; one that is gone already is a success. The controller's
// finalizer holds it while instances use it.
func DeleteClaim(ctx context.Context, client *kubernetes.Client, name string) error {
	err := client.ResourceClient(TransformerRegistrationGVR, "").Delete(ctx, name, metav1.DeleteOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}

// ReleaseClaim removes the controller's finalizer from a claim, as read. The
// test operation fails the patch when the finalizers moved since the read, so
// that no other one is dropped. A claim without it is left alone.
func ReleaseClaim(ctx context.Context, client *kubernetes.Client, claim *unstructured.Unstructured) error {
	i := slices.Index(claim.GetFinalizers(), ClaimFinalizer)
	if i < 0 {
		return nil
	}
	patch := fmt.Sprintf(`[{"op":"test","path":"/metadata/finalizers/%d","value":%q},{"op":"remove","path":"/metadata/finalizers/%d"}]`,
		i, ClaimFinalizer, i)
	_, err := client.ResourceClient(TransformerRegistrationGVR, "").Patch(ctx, claim.GetName(),
		types.JSONPatchType, []byte(patch), metav1.PatchOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}
