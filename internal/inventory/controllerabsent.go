package inventory

import (
	"context"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// The controller's Deployment, by the names every install of the controller
// module keeps, and the one of the earlier install, which may still be the
// controller of a cluster.
const (
	ControllerNamespace      = "opm-system"
	ControllerDeploymentName = "opm-controller-manager"

	EarlierControllerNamespace  = "opm-operator-system"
	EarlierControllerDeployment = "opm-operator-controller-manager"
)

var deploymentGVR = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}

// ControllerAbsent reports that the cluster certainly runs no controller:
// neither its Deployment nor the one of the earlier install exists, and no
// controller ever stamped the Platform, when that can be read. A controller
// that runs outside the cluster or under another name leaves that stamp. It is
// false whenever this cannot be told, such as for a caller who may not read
// the Deployments, and for a Deployment that is there but not ready.
func ControllerAbsent(ctx context.Context, client *kubernetes.Client) bool {
	if client == nil || client.Dynamic == nil {
		return false
	}
	for _, d := range []struct{ namespace, name string }{
		{ControllerNamespace, ControllerDeploymentName},
		{EarlierControllerNamespace, EarlierControllerDeployment},
	} {
		_, err := client.Dynamic.Resource(deploymentGVR).Namespace(d.namespace).Get(ctx, d.name, metav1.GetOptions{})
		if !apierrors.IsNotFound(err) {
			return false
		}
	}
	plat, err := client.Dynamic.Resource(PlatformGVR).Get(ctx, PlatformSingletonName, metav1.GetOptions{})
	if err != nil {
		return true
	}
	version, _, err := unstructured.NestedString(plat.Object, "status", "controllerVersion")
	return err == nil && version == ""
}
