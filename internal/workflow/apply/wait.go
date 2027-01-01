package apply

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/log"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/k8s/health"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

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
		var unknown *kubernetes.HealthUnknownError
		if errors.As(err, &unknown) {
			return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf(
				"instance %q was applied but the health of this version is not known: %w\nLook at it with:\n  opm instance status %s -n %s",
				name, err, name, namespace)}
		}
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf(
			"instance %q was applied but is not healthy: %w\nThe resources are in place. Inspect them with:\n  opm instance status %s -n %s%s",
			name, err, name, namespace, runTasksAgain(failedTasks(err), (*unstructured.Unstructured).GetName))}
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
			return &kubernetes.HealthUnknownError{Message: "the ModuleInstance was deleted while the command waited"}
		case rec.Terminating:
			return &kubernetes.HealthUnknownError{Message: "the ModuleInstance is being deleted"}
		case rec.Owner != inventory.OwnerCLI || rec.LastAppliedRenderDigest != digest:
			return &kubernetes.HealthUnknownError{Message: "its spec was changed again while the command waited"}
		}
		return nil
	}
}

// runTasksAgain says how the failed tasks among jobs run again, since the next
// apply leaves a task alone that did not change. A Job that the cluster cleans
// up counts as finished once it is gone, so only a change of it helps there.
// name is the Job in the command, for a caller that does not know which failed.
func runTasksAgain(jobs []*unstructured.Unstructured, name func(*unstructured.Unstructured) string) string {
	var commands, expiring []string
	for _, job := range jobs {
		if health.ExpiresAfterFinish(job) {
			expiring = append(expiring, "Job/"+job.GetName())
			continue
		}
		command := fmt.Sprintf("  kubectl delete job %s -n %s", name(job), job.GetNamespace())
		if !slices.Contains(commands, command) {
			commands = append(commands, command)
		}
	}
	var advice string
	if len(commands) > 0 {
		advice = "\nA failed task that did not change does not run again at the next apply. Repair the cause, delete the task and apply again. " +
			"This deletes the task and its pods, and no data of the app:\n" + strings.Join(commands, "\n")
	}
	if len(expiring) > 0 {
		advice += fmt.Sprintf("\nTo delete a task with ttlSecondsAfterFinished does not run it again, because an apply takes it as finished when it is gone (%s). "+
			"Repair the cause, change the spec of the task, such as a variable, and apply again.", strings.Join(expiring, ", "))
	}
	return advice
}

// failedTasks are the failed Jobs of a health wait.
func failedTasks(err error) []*unstructured.Unstructured {
	var failed *kubernetes.FailedError
	if !errors.As(err, &failed) {
		return nil
	}
	var jobs []*unstructured.Unstructured
	for _, f := range failed.Failed {
		if f.Reason == health.ReasonJobFailed {
			jobs = append(jobs, f.Object)
		}
	}
	return jobs
}

// runRenderedTasksAgain is the advice for a version of which a Job failed. The
// controller says only in words which one, so several are left open.
func runRenderedTasksAgain(req Request) string {
	tasks := slices.DeleteFunc(slices.Clone(req.Result.Resources), func(obj *unstructured.Unstructured) bool { return !kubernetes.IsJob(obj) })
	return runTasksAgain(tasks, func(job *unstructured.Unstructured) string {
		if len(tasks) == 1 {
			return job.GetName()
		}
		return "<name>"
	})
}

// resumeCommands lets the controller go on with a suspended instance. It is
// empty when nothing that suspends it is known.
func resumeCommands(bySpec, byNamespace bool, name, namespace string) string {
	var ways []string
	if byNamespace {
		ways = append(ways, fmt.Sprintf("Let the controller go on with all apps of the namespace with:\n"+
			"  kubectl annotate namespace %s %s-", namespace, opmlabels.AnnotationSuspend))
	}
	if bySpec {
		ways = append(ways, fmt.Sprintf("Let the controller go on with it with:\n"+
			"  kubectl patch moduleinstance %s -n %s --type=merge -p '{\"spec\":{\"suspend\":false}}'", name, namespace))
	}
	return strings.Join(ways, "\nIt is suspended by its own spec too. ")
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
			next = "The change is written. " + look + runRenderedTasksAgain(req)
		}
	case inventory.WaitSuspended:
		verdict = "its health is not known"
		next = "The change is written. " + look
		if resume := resumeCommands(unhealthy.SuspendedBySpec, unhealthy.SuspendedByNamespace, name, namespace); resume != "" {
			next = "The change is written. " + resume
		}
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
