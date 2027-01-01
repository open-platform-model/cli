package controller

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// podGVR is the core Pod resource, which the wait for the controller lists.
var podGVR = schema.GroupVersionResource{Version: "v1", Resource: "pods"}

// StopError reports that the controller was still there when the
// time to wait for it ran out. No ModuleInstance was changed.
type StopError struct {
	Elapsed time.Duration
	// Remaining names the controller's Deployment and pods that still exist.
	Remaining []string
}

func (e *StopError) Error() string {
	return fmt.Sprintf(
		"timed out after %s waiting for the controller to stop, still there: %s; no ModuleInstance was changed; "+
			"run the command again, with a longer --timeout if the pods need more time",
		e.Elapsed, strings.Join(e.Remaining, ", "))
}

// NotDeletedError refuses an uninstall that would have to remove
// finalizers while a controller it does not delete keeps running.
type NotDeletedError struct {
	Reason string
}

func (e *NotDeletedError) Error() string {
	return fmt.Sprintf(
		"uninstall does not delete the controller Deployment %s/%s (%s), so the controller would add the finalizer back; "+
			"no ModuleInstance was changed; delete that Deployment yourself, then run the command again",
		ControllerNamespace, ControllerDeploymentName, e.Reason)
}

// stopController deletes the recorded controller Deployment and waits, for at
// most timeout, until the Deployment and its pods are gone. A running
// controller puts its cleanup finalizer back, so no finalizer may be removed
// before this returns. A Deployment that is already gone is not an error; its
// pods are still waited for. It returns the live objects that are left to
// delete and the number of objects it deleted.
func stopController(ctx context.Context, client *kubernetes.Client, rec *inventory.Record, live []*unstructured.Unstructured, timeout time.Duration) (rest []*unstructured.Unstructured, deleted int, err error) {
	rest = slices.Clone(live)
	if i := slices.IndexFunc(rest, isControllerDeployment); i >= 0 {
		result, err := kubernetes.Delete(ctx, client, kubernetes.DeleteOptions{
			InstanceName:          ControllerInstanceName,
			Namespace:             ControllerNamespace,
			InstanceUUID:          rec.InstanceUUID,
			PreviousInstanceUUID:  rec.PreviousInstanceUUID,
			InventoryLive:         []*unstructured.Unstructured{rest[i]},
			InventoryRecordExists: true,
		})
		if err != nil {
			return nil, 0, fmt.Errorf("deleting the controller Deployment: %w", err)
		}
		if len(result.Errors) > 0 {
			return nil, 0, fmt.Errorf("deleting the controller Deployment: %w", &result.Errors[0])
		}
		if len(result.Marked) > 0 {
			return nil, 0, &NotDeletedError{Reason: "it is " + result.Marked[0].Reason}
		}
		if len(result.LeftBehind) > 0 {
			return nil, 0, &NotDeletedError{Reason: result.LeftBehind[0].Reason}
		}
		rest = append(rest[:i], rest[i+1:]...)
		deleted = result.Deleted
	} else {
		current, err := readControllerDeployment(ctx, client)
		if err != nil {
			return nil, 0, err
		}
		if current != nil && current.GetDeletionTimestamp() == nil {
			return nil, 0, &NotDeletedError{Reason: "the controller's instance record does not list it"}
		}
	}

	if err := waitForControllerStop(ctx, client, inventory.ResolveTimeout(timeout)); err != nil {
		return nil, 0, err
	}
	return rest, deleted, nil
}

// controllerDeploymentTarget names the controller Deployment.
func controllerDeploymentTarget() *unstructured.Unstructured {
	deploy := &unstructured.Unstructured{}
	deploy.SetAPIVersion("apps/v1")
	deploy.SetKind(kindDeployment)
	deploy.SetName(ControllerDeploymentName)
	deploy.SetNamespace(ControllerNamespace)
	return deploy
}

func isControllerDeployment(obj *unstructured.Unstructured) bool {
	return obj.GroupVersionKind().Group == "apps" && obj.GetKind() == kindDeployment &&
		obj.GetNamespace() == ControllerNamespace && obj.GetName() == ControllerDeploymentName
}

// readControllerDeployment returns the live controller Deployment, or nil when
// there is none.
func readControllerDeployment(ctx context.Context, client *kubernetes.Client) (*unstructured.Unstructured, error) {
	live, err := getObject(ctx, client, controllerDeploymentTarget())
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the controller Deployment: %w", err)
	}
	return live, nil
}

// controllerPods lists the pods of the controller Deployment: those owned by
// one of its ReplicaSets, which are named after it and the pod template hash.
// It needs no selector, so it also finds them once the Deployment is gone.
func controllerPods(ctx context.Context, client *kubernetes.Client) ([]*unstructured.Unstructured, error) {
	list, err := client.Dynamic.Resource(podGVR).Namespace(ControllerNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("listing the controller's pods: %w", err)
	}
	var pods []*unstructured.Unstructured
	for i := range list.Items {
		pod := &list.Items[i]
		replicaSet := ControllerDeploymentName + "-" + pod.GetLabels()["pod-template-hash"]
		if slices.ContainsFunc(pod.GetOwnerReferences(), func(o metav1.OwnerReference) bool {
			return o.Kind == "ReplicaSet" && o.Name == replicaSet
		}) {
			pods = append(pods, pod)
		}
	}
	return pods, nil
}

// waitForControllerStop waits until the controller Deployment and its pods are
// gone. The pods are listed again after each wait, so a pod that a ReplicaSet
// made meanwhile is waited for too.
func waitForControllerStop(ctx context.Context, client *kubernetes.Client, timeout time.Duration) error {
	output.Info("waiting for the controller to stop", "timeout", timeout)
	since := time.Now()
	waitCtx, cancel := context.WithDeadline(ctx, since.Add(timeout))
	defer cancel()

	for {
		pods, err := controllerPods(waitCtx, client)
		if err == nil {
			targets := append([]*unstructured.Unstructured{controllerDeploymentTarget()}, pods...)
			err = kubernetes.WaitAbsent(waitCtx, client, targets, since)
		}
		if err == nil && len(pods) == 0 {
			return nil
		}
		if errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
			return controllerStopTimeout(ctx, client, time.Since(since).Round(time.Second))
		}
		if err != nil {
			return fmt.Errorf("waiting for the controller to stop: %w", err)
		}
		select {
		case <-waitCtx.Done():
		case <-time.After(kubernetes.WaitPollInterval):
		}
	}
}

// controllerStopTimeout reads what is left of the controller and reports it.
func controllerStopTimeout(ctx context.Context, client *kubernetes.Client, elapsed time.Duration) error {
	deploy, err := readControllerDeployment(ctx, client)
	if err != nil {
		return err
	}
	pods, err := controllerPods(ctx, client)
	if err != nil {
		return err
	}
	if deploy != nil {
		pods = append([]*unstructured.Unstructured{deploy}, pods...)
	}
	if len(pods) == 0 {
		// It went as the time ran out.
		return nil
	}
	return &StopError{Elapsed: elapsed, Remaining: kubernetes.DescribeObjectList(pods)}
}
