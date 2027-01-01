package apply

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/log"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/k8s/health"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// waitForHealthy blocks until every one of resources reads healthy on the
// cluster, one of them has failed for good, or timeout runs out. The timeout is a fresh --timeout that
// starts with this wait, not what the apply's CustomResourceDefinition wait
// left over. It uses the shared poll loop in internal/kubernetes, so a resource that
// disappears after being applied fails the wait at once and a timeout names
// every resource still pending.
// The resources are already applied and recorded when it runs; a failure here
// leaves them in place, and the error says how to inspect them.
func waitForHealthy(ctx context.Context, req Request, resources []*unstructured.Unstructured, timeout time.Duration, instanceLog *log.Logger) error {
	if len(resources) == 0 {
		return nil
	}

	start := time.Now()
	instanceLog.Info(fmt.Sprintf("waiting for %d resource(s) to become healthy", len(resources)), "timeout", timeout)

	waitCtx, cancel := context.WithDeadline(ctx, start.Add(timeout))
	defer cancel()

	if err := kubernetes.WaitHealthy(waitCtx, req.K8sClient, resources, start, stillApplied(req)); err != nil {
		if canceled(ctx) {
			return interrupted(instanceLog, "everything was applied and recorded; the wait for health was not finished")
		}
		name, namespace := req.Result.Instance.Name, req.Result.Instance.Namespace
		var superseded *kubernetes.SupersededError
		if errors.As(err, &superseded) {
			return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf(
				"instance %q was applied but the health of this version is not known: %w\nLook at it with:\n  opm instance status %s -n %s",
				name, err, name, namespace)}
		}
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf(
			"instance %q was applied but is not healthy: %w\nThe resources are in place. Inspect them with:\n  opm instance status %s -n %s%s",
			name, err, name, namespace, runFailedTasksAgain(err))}
	}

	output.Println(output.FormatCheckmark("Instance healthy"))
	return nil
}

// stillApplied says whether the record still holds the render of this apply:
// another apply can replace the objects while this one waits for them. It is
// nil for an apply that recorded nothing.
func stillApplied(req Request) func(context.Context) error {
	digest := req.Result.RenderDigest
	name, namespace := req.Result.Instance.Name, req.Result.Instance.Namespace
	if digest == "" || req.Result.Instance.UUID == "" {
		return nil
	}
	return func(ctx context.Context) error {
		rec, err := inventory.GetRecord(ctx, req.K8sClient, name, namespace)
		switch {
		case err != nil:
			return fmt.Errorf("the ModuleInstance could not be read, so it is not known whether this version is still the applied one: %w", err)
		case rec == nil:
			return &kubernetes.SupersededError{Message: "the ModuleInstance was deleted while the command waited"}
		case rec.Terminating:
			return &kubernetes.SupersededError{Message: "the ModuleInstance is being deleted"}
		case rec.Owner != inventory.OwnerCLI || rec.LastAppliedRenderDigest != digest:
			return &kubernetes.SupersededError{Message: "its spec was changed again while the command waited"}
		}
		return nil
	}
}

// taskStays says why the next apply does not run a failed task again.
const taskStays = "\nA failed task that did not change does not run again at the next apply. Repair the cause, delete the task and apply again. " +
	"This deletes the task and its pods, and no data of the app:\n"

// runFailedTasksAgain is the advice for the failed Jobs of a health wait.
func runFailedTasksAgain(err error) string {
	var failed *kubernetes.FailedError
	if !errors.As(err, &failed) {
		return ""
	}
	var commands []string
	for _, f := range failed.Failed {
		if f.Reason == health.ReasonJobFailed {
			commands = append(commands, fmt.Sprintf("  kubectl delete job %s -n %s", f.Object.GetName(), f.Object.GetNamespace()))
		}
	}
	if len(commands) == 0 {
		return ""
	}
	return taskStays + strings.Join(commands, "\n")
}

// waitForControllerHealth blocks until the controller reports the instance
// healthy for the spec of generation, which is written when it runs.
// unchanged says that the write left the spec as it was. A signal ends the
// wait, not the process, so that the command can say how far it got.
func waitForControllerHealth(ctx context.Context, req Request, generation int64, unchanged bool) error {
	name, namespace := req.Result.Instance.Name, req.Result.Instance.Namespace
	ctx, stopSignals := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	context.AfterFunc(ctx, stopSignals)

	if !unchanged {
		req.Log.Info("waiting for the controller to reconcile", "generation", generation)
	}
	err := inventory.WaitForHealthy(ctx, req.K8sClient, inventory.HealthyWait{
		Name: name, Namespace: namespace, Generation: generation, Unchanged: unchanged,
		Timeout: req.Options.Timeout,
		Say:     func(msg string) { req.Log.Info(msg) },
	})
	var unhealthy *inventory.UnhealthyError
	switch {
	case err == nil:
		output.Println(output.FormatCheckmark("Instance healthy"))
		return nil
	case canceled(ctx):
		return interrupted(req.Log, "the change is written and the controller goes on with it; the wait for health was not finished")
	case !errors.As(err, &unhealthy):
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err}
	}

	code := opmexit.ExitGeneralError
	if unhealthy.NeverRead {
		code = cmdutil.ExitCodeFromK8sError(unhealthy.Err)
	}
	verdict := "is not healthy"
	look := fmt.Sprintf("Look at it with:\n  opm instance status %s -n %s", name, namespace)
	next := "The change is written and the controller goes on with it. " + look
	switch unhealthy.End {
	case inventory.WaitTimedOut:
	case inventory.WaitFailed:
		if unhealthy.Reason == health.ReasonJobFailed {
			next = "The change is written. " + look + taskStays + fmt.Sprintf("  kubectl delete job <name> -n %s", namespace)
		}
	case inventory.WaitSuspended:
		verdict = "its health is not known"
		next = fmt.Sprintf("The change is written. Let the controller go on with it with:\n"+
			"  kubectl patch moduleinstance %s -n %s --type=merge -p '{\"spec\":{\"suspend\":false}}'", name, namespace)
	case inventory.WaitNotReconciled:
		next = fmt.Sprintf("The change is written and the controller will retry. Investigate with:\n  kubectl describe moduleinstance %s -n %s", name, namespace)
	case inventory.WaitGone:
		next = fmt.Sprintf("Look at what is left with:\n  kubectl get moduleinstance %s -n %s", name, namespace)
	case inventory.WaitChanged:
		verdict, next = "the health of this version is not known", look
	case inventory.WaitRequestRefused:
		verdict, next = "its health is not known", "The spec is written. "+look
	}
	return &opmexit.ExitError{Code: code, Err: fmt.Errorf("instance %q was applied but %s: %w\n%s", name, verdict, unhealthy, next)}
}
