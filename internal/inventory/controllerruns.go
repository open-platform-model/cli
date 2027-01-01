package inventory

import (
	"context"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// ControllerRun is whether a controller works in a cluster.
type ControllerRun struct {
	// Runs says that a Deployment asks for a replica, and Ready that a pod of
	// it is ready. Namespace and Name are that Deployment.
	Runs, Ready     bool
	Namespace, Name string
	// Unseen says that the caller may not read a Deployment, and that none of
	// the others runs.
	Unseen bool
}

// ReadControllerRun looks at the Deployments of the controller. A read that
// fails other than with "not found" or a refusal is an error.
func ReadControllerRun(ctx context.Context, client *kubernetes.Client) (ControllerRun, error) {
	found, err := findRunningController(ctx, client)
	if err != nil {
		return ControllerRun{}, err
	}
	return ControllerRun{
		Runs: found.runs == runsOne, Ready: found.ready, Namespace: found.namespace, Name: found.name,
		Unseen: found.runs == runsUnseen || found.unseen,
	}, nil
}
