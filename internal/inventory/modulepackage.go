package inventory

import (
	"context"
	"fmt"
	"sort"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// PackagesOfInstance names the ModulePackages in namespace whose
// status.instanceUUID is instanceUUID: each installs the same instance. A
// cluster without the ModulePackage CRD, and a caller who may not list
// packages, give no names and no error.
func PackagesOfInstance(ctx context.Context, client *kubernetes.Client, namespace, instanceUUID string) ([]string, error) {
	if instanceUUID == "" {
		return nil, nil
	}
	list, err := client.ResourceClient(ModulePackageGVR, namespace).List(ctx, metav1.ListOptions{})
	switch {
	case apierrors.IsNotFound(err) || apierrors.IsForbidden(err):
		output.Debug("ModulePackages not checked", "namespace", namespace, "error", err)
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("listing ModulePackages in namespace %q: %w", namespace, err)
	}
	var names []string
	for i := range list.Items {
		uuid, _, _ := unstructured.NestedString(list.Items[i].Object, "status", "instanceUUID") //nolint:errcheck // a package without one has no identity yet
		if uuid == instanceUUID {
			names = append(names, list.Items[i].GetName())
		}
	}
	sort.Strings(names)
	return names, nil
}
