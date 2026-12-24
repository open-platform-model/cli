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
// module keeps.
const (
	ControllerNamespace      = "opm-system"
	ControllerDeploymentName = "opm-controller-manager"
)

var deploymentGVR = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}

// ControllerAbsent reports that no controller runs in the cluster: its
// Deployment does not exist, or is scaled to none. It is false whenever that
// cannot be told, such as for a caller who may not read the Deployment, and
// for a Deployment that is only not ready, which may be a restart.
func ControllerAbsent(ctx context.Context, client *kubernetes.Client) bool {
	if client == nil || client.Dynamic == nil {
		return false
	}
	deploy, err := client.Dynamic.Resource(deploymentGVR).Namespace(ControllerNamespace).
		Get(ctx, ControllerDeploymentName, metav1.GetOptions{})
	if err != nil {
		return apierrors.IsNotFound(err)
	}
	replicas, set, err := unstructured.NestedInt64(deploy.Object, "spec", "replicas")
	return err == nil && set && replicas == 0
}
