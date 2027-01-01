package inventory

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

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

// controllerFound is what a look for a running controller found.
type controllerFound struct {
	runs controllerRuns
	// namespace and name are the Deployment that runs, for runsOne.
	namespace, name string
	// ready says that a pod of that Deployment is ready.
	ready bool
	// unseen says that the Deployment of the earlier install may not be read,
	// while the present one was read and holds no running controller.
	unseen bool
	// account is the ServiceAccount of its pods, and defaultAccount the one of
	// its flag --default-service-account.
	account, defaultAccount string
}

// findRunningController reads the controller's Deployment and the one of the
// earlier install. A read that fails other than with "not found" or a refusal
// is returned, to be tried again. A refusal on the earlier install alone does
// not make the answer unknown: it is noted.
func findRunningController(ctx context.Context, client *kubernetes.Client) (controllerFound, error) {
	found := controllerFound{runs: runsNone}
	for i, d := range []struct{ namespace, name string }{
		{ControllerNamespace, ControllerDeploymentName},
		{EarlierControllerNamespace, EarlierControllerDeployment},
	} {
		deployment, err := client.Dynamic.Resource(deploymentGVR).Namespace(d.namespace).Get(ctx, d.name, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			continue
		case apierrors.IsForbidden(err) && i == 0:
			found.runs = runsUnseen
			continue
		case apierrors.IsForbidden(err):
			found.unseen = found.runs == runsNone
			continue
		case err != nil:
			return controllerFound{}, fmt.Errorf("reading Deployment %s/%s: %w", d.namespace, d.name, err)
		}
		if asksForReplicas(deployment) {
			ready, _, _ := unstructured.NestedInt64(deployment.Object, "status", "readyReplicas") //nolint:errcheck // absent is none
			account, defaultAccount := accountsOf(deployment)
			return controllerFound{
				runs: runsOne, namespace: d.namespace, name: d.name, ready: ready > 0,
				account: account, defaultAccount: defaultAccount,
			}, nil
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

// accountsOf reads from the Deployment of the controller as whom its pods run,
// and the flag that names the account for an instance without one.
func accountsOf(deployment *unstructured.Unstructured) (own, byDefault string) {
	var typed appsv1.Deployment
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(deployment.Object, &typed); err != nil {
		return "", ""
	}
	pod := typed.Spec.Template.Spec
	const flag = "default-service-account"
	for i := range pod.Containers {
		args := slices.Concat(pod.Containers[i].Command, pod.Containers[i].Args)
		for j, arg := range args {
			name, value, joined := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
			switch {
			case name != flag || !strings.HasPrefix(arg, "-"):
			case joined:
				byDefault = value
			case j+1 < len(args):
				byDefault = args[j+1]
			}
		}
	}
	return cmp.Or(pod.ServiceAccountName, "default"), byDefault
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
	w, err := awaitAcknowledgement(ctx, client, read, timeout, false, waiting)
	switch {
	case err != nil:
		return "", err
	case w.answered:
		return "", nil
	case w.found.runs == runsNone:
		return w.noController(), nil
	}
	return w.unanswered()
}

// awaitAcknowledgement is the wait behind AwaitHandover. It returns when there
// is nothing to await, when no controller runs or when the time is up, and
// leaves it to the caller what follows from that. With onlyReady the wait for a
// controller without a ready pod is a short one.
func awaitAcknowledgement(ctx context.Context, client *kubernetes.Client, read func(context.Context) (*Record, error),
	timeout time.Duration, onlyReady bool, waiting func(),
) (*handoverWait, error) {
	rec, err := read(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading inventory: %w", err)
	}
	w := &handoverWait{start: time.Now(), timeout: ResolveTimeout(timeout), onlyReady: onlyReady}
	for first := true; ; first = false {
		if err == nil && nothingToAwait(rec) {
			w.last, w.readErr, w.answered = rec, nil, true
			return w, nil
		}
		if err == nil {
			w.last, w.readErr = rec, nil
		} else {
			w.readErr = err
		}
		w.lookForController(ctx, client)
		if w.found.runs == runsNone {
			return w, nil
		}
		if first {
			waiting()
		}
		if time.Since(w.start) >= w.limit() {
			return w, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(handoverPoll):
		}
		rec, err = read(ctx)
		if apierrors.IsForbidden(err) || apierrors.IsUnauthorized(err) {
			return nil, fmt.Errorf("reading inventory: %w", err)
		}
	}
}

// handoverWait is a wait for the controller's acknowledgement.
type handoverWait struct {
	start   time.Time
	timeout time.Duration
	// onlyReady says that a controller without a ready pod is not awaited for
	// the whole timeout.
	onlyReady bool
	// answered says that nothing is left to await for last, which is nil when
	// the record is gone.
	answered bool
	// last is the record as last read, readErr the failure of the reads
	// since.
	last    *Record
	readErr error
	found   controllerFound
	runsErr error
}

// lookForController finds out whether a controller runs, unless that is known.
// A controller that restarts has a ready pod again within the short wait, so
// that is asked once more at its end.
func (w *handoverWait) lookForController(ctx context.Context, client *kubernetes.Client) {
	if w.found.runs == runsUnasked || w.doesNotStart() && time.Since(w.start) >= w.limit() {
		w.found, w.runsErr = findRunningController(ctx, client)
	}
}

// noController is what to say when no controller is taken to run: nothing,
// unless one of the two places could not be looked at.
func (w *handoverWait) noController() string {
	if !w.found.unseen {
		return ""
	}
	return fmt.Sprintf("no right to read Deployment %s/%s, so a controller of the earlier install would not be seen: "+
		"if one is still applying instance %q, objects it adds may stay in the cluster",
		EarlierControllerNamespace, EarlierControllerDeployment, w.last.Name)
}

func (w *handoverWait) tookOver() bool {
	return slices.Contains(w.last.Finalizers, CleanupFinalizer)
}

// acknowledgedBefore reports that the controller let go of an earlier spec of
// the instance.
func (w *handoverWait) acknowledgedBefore() bool {
	ready := w.last.ReadyCondition()
	return ready != nil && ready.Reason == reasonManagedExternally
}

// doesNotStart reports a controller that is installed and has no ready pod,
// where that matters.
func (w *handoverWait) doesNotStart() bool {
	return w.onlyReady && w.found.runs == runsOne && !w.found.ready
}

// limit is how long the wait lasts, never longer than the caller's timeout.
func (w *handoverWait) limit() time.Duration {
	switch {
	case !w.tookOver():
		return min(HandoverGrace, w.timeout)
	case w.found.runs == runsUnseen, w.doesNotStart():
		return min(HandoverBlindWait, w.timeout)
	default:
		return w.timeout
	}
}

// unanswered is the end of a wait the controller did not answer.
func (w *handoverWait) unanswered() (warning string, err error) {
	name, namespace, after := w.last.Name, w.last.Namespace, w.limit()
	// An instance the controller never took over is not held for a read that
	// failed: an earlier one succeeded.
	if w.readErr != nil && !w.tookOver() {
		return fmt.Sprintf("the instance could not be read again within %s; going on with the recorded list of objects", after), nil
	}
	if w.readErr != nil {
		return "", fmt.Errorf("the instance could not be read again while waiting for the controller, so its list of objects "+
			"may be an old one; nothing was deleted: reading inventory: %w", w.readErr)
	}
	switch {
	case w.found.runs == runsUnseen:
		return fmt.Sprintf("could not see whether a controller runs (no right to read its Deployment) and instance %q was not "+
			"acknowledged within %s: if a controller was still applying it, objects it added may stay in the cluster", name, after), nil
	case !w.tookOver() || w.acknowledgedBefore():
		return fmt.Sprintf("the controller did not answer within %s; going on with the recorded list of objects", after), nil
	case w.runsErr != nil:
		return "", fmt.Errorf("the controller has not acknowledged instance %q within %s, and whether one runs is not known; "+
			"nothing was deleted: %w", name, after, w.runsErr)
	}
	return "", fmt.Errorf("the controller has not acknowledged within %s that instance %q in namespace %q is no longer its to apply, "+
		"so an apply of it may still be under way; nothing was deleted\n"+
		"Repair the controller and run the command again. If it cannot be repaired now, either scale it to zero:\n"+
		"  kubectl -n %s scale deploy %s --replicas=0\n"+
		"The delete then goes ahead, and the ModuleInstance stays in Terminating until a controller runs again or its finalizer is removed;\n"+
		"or, when it is broken for good, remove the finalizer of this instance. The controller then never cleans up after it, "+
		"and an object it added after the last record stays in the cluster:\n"+
		"  kubectl patch moduleinstance %s -n %s --type=merge -p '{\"metadata\":{\"finalizers\":null}}'",
		after, name, namespace, w.found.namespace, w.found.name, name, namespace)
}
