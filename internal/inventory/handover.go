package inventory

import (
	"context"
	"fmt"
	"slices"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// reasonManagedExternally is the reason of the Ready condition with which the
// controller acknowledges that an instance is not its to apply.
const reasonManagedExternally = "ManagedExternally"

// handoverPoll is how often the record is read again while the controller's
// acknowledgement is awaited. HandoverGrace is how long it is awaited for an
// instance the controller never took over, and HandoverBlindWait how long for
// one it took over when the caller may not see whether a controller runs.
// Variables so that tests can be quick; only tests may change them.
var (
	handoverPoll      = 200 * time.Millisecond
	HandoverGrace     = 10 * time.Second
	HandoverBlindWait = 15 * time.Second
)

// handoverAcknowledged reports that no apply of the controller is under way or
// will start for r: the controller has acknowledged the present spec, or, for
// an instance that is being deleted, has let go of it.
func (r *Record) handoverAcknowledged() bool {
	if r.Terminating {
		return !slices.Contains(r.Finalizers, CleanupFinalizer)
	}
	ready := r.ReadyCondition()
	return ready != nil && ready.Reason == reasonManagedExternally && !r.Stale(ready)
}

// controllerRuns is what the Deployments of the controller say.
type controllerRuns int

const (
	// runsUnasked: the Deployments are not read yet, or the read failed.
	runsUnasked controllerRuns = iota
	// runsNone: there is no Deployment, or each one asks for no replica, so
	// nothing applies, whatever a Platform or an instance remembers.
	runsNone
	// runsOne: a Deployment asks for a replica.
	runsOne
	// runsUnseen: the caller may not read the Deployments.
	runsUnseen
)

// findRunningController reads the controller's Deployment and the one of the
// earlier install. A read that fails other than with "not found" or a refusal
// is returned, to be tried again.
func findRunningController(ctx context.Context, client *kubernetes.Client) (controllerRuns, error) {
	found := runsNone
	for _, d := range []struct{ namespace, name string }{
		{ControllerNamespace, ControllerDeploymentName},
		{EarlierControllerNamespace, EarlierControllerDeployment},
	} {
		deployment, err := client.Dynamic.Resource(deploymentGVR).Namespace(d.namespace).Get(ctx, d.name, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			continue
		case apierrors.IsForbidden(err):
			found = runsUnseen
			continue
		case err != nil:
			return runsUnasked, fmt.Errorf("reading Deployment %s/%s: %w", d.namespace, d.name, err)
		}
		if asksForReplicas(deployment) {
			return runsOne, nil
		}
	}
	return found, nil
}

// asksForReplicas reports that a Deployment asks for at least one replica,
// which is what one without the field does.
func asksForReplicas(deployment *unstructured.Unstructured) bool {
	replicas, set, err := unstructured.NestedInt64(deployment.Object, "spec", "replicas")
	return err != nil || !set || replicas != 0
}

// nothingToAwait reports that no wait is due for the record: it is gone, which
// is the caller's to report, the controller applies it, or the controller has
// let go of it.
func nothingToAwait(rec *Record) bool {
	return rec == nil || ResolveOwnership(rec) == ModeControllerOwned || rec.handoverAcknowledged()
}

// AwaitHandover returns when the list of objects of an instance the CLI owns
// can be read: an apply of the controller, begun before the owner changed, may
// still be writing objects and the list. read gives the record anew.
//
// Nothing is waited for when the instance is controller-managed, gone or
// acknowledged, and when no controller runs. Else the wait is for timeout when
// a controller runs that took the instance over, for HandoverGrace when it
// never took it over, and for HandoverBlindWait at most when the caller may
// not see whether one runs; never longer than timeout. A read that fails
// during the wait is no answer and is tried again. When the wait ends without
// an answer, an instance that a running controller took over and never
// acknowledged is an error, and so is a record that cannot be read: nothing may
// be deleted on such a list. Any other goes on with a warning. waiting is
// called once before the first wait.
func AwaitHandover(ctx context.Context, client *kubernetes.Client, read func(context.Context) (*Record, error),
	timeout time.Duration, waiting func(),
) (warning string, err error) {
	rec, err := read(ctx)
	if err != nil {
		return "", fmt.Errorf("reading inventory: %w", err)
	}
	w := handoverWait{start: time.Now(), timeout: ResolveTimeout(timeout)}
	for first := true; ; first = false {
		if err == nil && nothingToAwait(rec) {
			return "", nil
		}
		if err == nil {
			w.last, w.readErr = rec, nil
		} else {
			w.readErr = err
		}
		if w.runs == runsUnasked {
			w.runs, w.runsErr = findRunningController(ctx, client)
			if w.runs == runsNone {
				return "", nil
			}
		}
		if first {
			waiting()
		}
		if time.Since(w.start) >= w.limit() {
			return w.unanswered()
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(handoverPoll):
		}
		rec, err = read(ctx)
		if apierrors.IsForbidden(err) || apierrors.IsUnauthorized(err) {
			return "", fmt.Errorf("reading inventory: %w", err)
		}
	}
}

// handoverWait is a wait for the controller's acknowledgement.
type handoverWait struct {
	start   time.Time
	timeout time.Duration
	// last is the record as last read, readErr the failure of the reads
	// since.
	last    *Record
	readErr error
	runs    controllerRuns
	runsErr error
}

func (w *handoverWait) tookOver() bool {
	return slices.Contains(w.last.Finalizers, CleanupFinalizer)
}

// limit is how long the wait lasts, never longer than the caller's timeout.
func (w *handoverWait) limit() time.Duration {
	switch {
	case !w.tookOver():
		return min(HandoverGrace, w.timeout)
	case w.runs == runsUnseen:
		return min(HandoverBlindWait, w.timeout)
	default:
		return w.timeout
	}
}

// unanswered is the end of a wait the controller did not answer.
func (w *handoverWait) unanswered() (warning string, err error) {
	name, namespace, after := w.last.Name, w.last.Namespace, w.limit()
	if w.readErr != nil {
		return "", fmt.Errorf("the instance could not be read again while waiting for the controller, so its list of objects "+
			"may be an old one; nothing was deleted: reading inventory: %w", w.readErr)
	}
	ready := w.last.ReadyCondition()
	acknowledgedBefore := ready != nil && ready.Reason == reasonManagedExternally
	switch {
	case w.runs == runsUnseen:
		return fmt.Sprintf("could not see whether a controller runs (no right to read its Deployment) and instance %q was not "+
			"acknowledged within %s: if a controller was still applying it, objects it added may stay in the cluster", name, after), nil
	case !w.tookOver() || acknowledgedBefore:
		return fmt.Sprintf("the controller did not answer within %s; going on with the recorded list of objects", after), nil
	case w.runsErr != nil:
		return "", fmt.Errorf("the controller has not acknowledged instance %q within %s, and whether one runs is not known; "+
			"nothing was deleted: %w", name, after, w.runsErr)
	}
	return "", fmt.Errorf("the controller has not acknowledged within %s that instance %q in namespace %q is no longer its to apply, "+
		"so an apply of it may still be under way; nothing was deleted\n"+
		"Repair the controller and run the command again. If it cannot be repaired now, either scale it to zero:\n"+
		"  kubectl -n %s scale deploy %s --replicas=0\n"+
		"or, when it is broken for good, remove the finalizer of this instance. The controller then never cleans up after it, "+
		"and an object it added after the last record stays in the cluster:\n"+
		"  kubectl patch moduleinstance %s -n %s --type=merge -p '{\"metadata\":{\"finalizers\":null}}'",
		after, name, namespace, ControllerNamespace, ControllerDeploymentName, name, namespace)
}
