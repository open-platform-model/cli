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

// ControllerPresence is what a command can tell about the controller of a
// cluster.
type ControllerPresence int

const (
	// ControllerAssumed is a controller that is there, or that cannot be told
	// to be missing: a Deployment that is there, ready or not, or one the
	// caller may not read.
	ControllerAssumed ControllerPresence = iota
	// ControllerNotFound is neither Deployment in a cluster whose Platform a
	// controller has stamped: it was uninstalled, or it runs outside the
	// cluster or under another name.
	ControllerNotFound
	// ControllerAbsent is certainly none: neither Deployment, and there is no
	// Platform or no controller ever stamped it.
	ControllerAbsent
)

// FindController looks for the controller's Deployment and the one of the
// earlier install, and then for the stamp a controller leaves on the Platform.
func FindController(ctx context.Context, client *kubernetes.Client) ControllerPresence {
	if client == nil || client.Dynamic == nil {
		return ControllerAssumed
	}
	for _, d := range []struct{ namespace, name string }{
		{ControllerNamespace, ControllerDeploymentName},
		{EarlierControllerNamespace, EarlierControllerDeployment},
	} {
		_, err := client.Dynamic.Resource(deploymentGVR).Namespace(d.namespace).Get(ctx, d.name, metav1.GetOptions{})
		if !apierrors.IsNotFound(err) {
			return ControllerAssumed
		}
	}
	plat, err := client.Dynamic.Resource(PlatformGVR).Get(ctx, PlatformSingletonName, metav1.GetOptions{})
	// Only "there is none" says anything; a read that is denied or fails
	// leaves the question open.
	if apierrors.IsNotFound(err) {
		return ControllerAbsent
	}
	if err != nil {
		return ControllerAssumed
	}
	version, _, err := unstructured.NestedString(plat.Object, "status", "controllerVersion")
	if err == nil && version == "" {
		return ControllerAbsent
	}
	return ControllerNotFound
}
