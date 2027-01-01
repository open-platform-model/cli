package apply

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/charmbracelet/log"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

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

	if err := kubernetes.WaitHealthy(waitCtx, req.K8sClient, resources, start); err != nil {
		if canceled(ctx) {
			return interrupted(instanceLog, "everything was applied and recorded; the wait for health was not finished")
		}
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf(
			"instance %q was applied but is not healthy: %w\nThe resources are in place. Inspect them with:\n  opm instance status %s -n %s",
			req.Result.Instance.Name, err, req.Result.Instance.Name, req.Result.Instance.Namespace)}
	}

	output.Println(output.FormatCheckmark("Instance healthy"))
	return nil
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
	case inventory.WaitTimedOut, inventory.WaitFailed:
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
