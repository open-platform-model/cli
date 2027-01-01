package apply

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// guardDisks refuses, before the first write, an apply that would start an app
// on another disk than the one that holds its data. No option of the apply
// reaches it. A namespace the apply creates holds no disk and is not read.
// byController: the controller applies the objects, so an older one sets the
// fields that an object names to be left alone.
func guardDisks(ctx context.Context, req Request, rec *inventory.Record, resources []*unstructured.Unstructured, newNamespaces []string,
	byController, nothingChanged bool,
) error {
	resources = slices.DeleteFunc(slices.Clone(resources), func(o *unstructured.Unstructured) bool {
		return slices.Contains(newNamespaces, o.GetNamespace())
	})
	err := kubernetes.CheckDisks(ctx, req.K8sClient, resources, kubernetes.DiskCheck{
		Instance:        req.Result.Instance.Name,
		SameRender:      rec.LastApplied(req.Result.RenderDigest),
		AllowUnreadable: byController,
		// Only a StatefulSet is judged, so the Platform is read only for one.
		IgnoresUnmanaged: byController && slices.ContainsFunc(resources, isStatefulSet) &&
			!inventory.ControllerLeavesFieldsAlone(ctx, req.K8sClient),
	})
	var refusal *kubernetes.DiskRefusalError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &refusal):
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}
	default:
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf("%w\n%s", err, stoppedLine(nothingChanged))}
	}
}

func isStatefulSet(obj *unstructured.Unstructured) bool {
	gvk := obj.GroupVersionKind()
	return gvk.Group == "apps" && gvk.Kind == "StatefulSet"
}
