package inventory

import (
	"context"
	"fmt"
	"sort"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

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

// PackagesByInstanceName names the ModulePackages in namespace that install an
// instance of the given name, judged by the instance label of the objects each
// one records. A cluster without the CRD and a caller who may not read give no
// names: the answer only explains why no ModuleInstance was found.
func PackagesByInstanceName(ctx context.Context, client *kubernetes.Client, namespace, name string) []string {
	list, err := client.ResourceClient(ModulePackageGVR, namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		output.Debug("ModulePackages not checked", "namespace", namespace, "error", err)
		return nil
	}
	var names []string
	for i := range list.Items {
		if packageInstalls(ctx, client, &list.Items[i], name) {
			names = append(names, list.Items[i].GetName())
		}
	}
	sort.Strings(names)
	return names
}

// packageObjectsRead is how many of a package's objects are tried before it is
// left out: one that can be read answers.
const packageObjectsRead = 3

// packageInstalls reports whether the first object of pkg that can be read
// carries the instance name.
func packageInstalls(ctx context.Context, client *kubernetes.Client, pkg *unstructured.Unstructured, name string) bool {
	raw, _, _ := unstructured.NestedMap(pkg.Object, "status", "inventory") //nolint:errcheck // a wrong-typed field records nothing
	entries := inventoryFromWire(raw).Entries
	for _, e := range entries[:min(len(entries), packageObjectsRead)] {
		objects, err := client.ResourceClientFor(ctx, schema.GroupVersionKind{Group: e.Group, Version: e.Version, Kind: e.Kind}, e.Namespace)
		if err != nil {
			continue
		}
		obj, err := objects.Get(ctx, e.Name, metav1.GetOptions{})
		if err != nil {
			continue
		}
		return obj.GetLabels()[opmlabels.ModuleInstanceName] == name
	}
	return false
}

// PackageNames names, as <namespace>/<name>, the ModulePackages of namespace,
// of every namespace when it is empty. None on a cluster without the CRD and
// for a caller who may not list them.
func PackageNames(ctx context.Context, client *kubernetes.Client, namespace string) []string {
	list, err := client.ResourceClient(ModulePackageGVR, namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		output.Debug("ModulePackages not listed", "namespace", namespace, "error", err)
		return nil
	}
	names := make([]string, 0, len(list.Items))
	for i := range list.Items {
		names = append(names, list.Items[i].GetNamespace()+"/"+list.Items[i].GetName())
	}
	sort.Strings(names)
	return names
}
