package inventory

import (
	"context"
	"errors"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/open-platform-model/library/opm/k8s/health"

	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// WaitEnd says why a wait for a healthy instance did not end well.
type WaitEnd int

const (
	// WaitTimedOut: the time was over before the controller reported it
	// healthy.
	WaitTimedOut WaitEnd = iota
	// WaitNotReconciled: the controller reported the reconcile as failed.
	WaitNotReconciled
	// WaitChanged: the spec changed after the write that is waited for.
	WaitChanged
	// WaitGone: the instance is gone or is being deleted.
	WaitGone
	// WaitRequestRefused: the cluster refused the request to look again.
	WaitRequestRefused
	// WaitFailed: the controller reported that an object has failed.
	WaitFailed
	// WaitSuspended: the instance is suspended, so the controller does nothing
	// with it.
	WaitSuspended
)

// reasonSuspended is the reason of Ready=False on a suspended instance.
const reasonSuspended = "Suspended"

// HealthyWait is the wait for one instance that the controller manages.
type HealthyWait struct {
	Name, Namespace string
	// Generation is the generation of the spec that was written.
	Generation int64
	// Unchanged says that the write changed nothing, so that no look of the
	// controller follows from it: the wait asks for one first.
	Unchanged bool
	// Timeout covers the reconcile and the health. Zero or less is
	// DefaultReconcileTimeout.
	Timeout time.Duration
	// Say gets each step of the wait once, for the user. It may be nil.
	Say func(msg string)
}

// UnhealthyError is a wait that did not end well.
type UnhealthyError struct {
	End     WaitEnd
	Message string
	// Reason is the reason of the report behind a WaitFailed.
	Reason string
	// SuspendedBySpec says, for a WaitSuspended, that spec.suspend does it.
	SuspendedBySpec bool
	// SuspendedByNamespace says, for a WaitSuspended, that the annotation of
	// the namespace does it, as far as this user may read the namespace.
	SuspendedByNamespace bool
	// Err is the failed read or request behind it, when there is one.
	Err error
	// NeverRead says that no read of the instance worked; Err is the last one.
	NeverRead bool
}

func (e *UnhealthyError) Error() string { return e.Message }

func (e *UnhealthyError) Unwrap() error { return e.Err }

// WaitForHealthy waits until the controller reports the instance healthy for
// w.Generation. It reads the instance only, never its objects. It returns nil
// then, the error of ctx when ctx is canceled, and else an *UnhealthyError.
func WaitForHealthy(ctx context.Context, client *kubernetes.Client, w HealthyWait) error {
	wait := &healthyWaiter{HealthyWait: w, client: client}
	wait.Timeout = ResolveTimeout(w.Timeout)
	budget, cancel := context.WithTimeout(ctx, wait.Timeout)
	defer cancel()

	ticker := time.NewTicker(reconcilePollInterval)
	defer ticker.Stop()
	left := min(lastLookBefore, wait.Timeout/4)
	lastLook := time.NewTimer(wait.Timeout - left)
	defer lastLook.Stop()

	for {
		if done, err := wait.look(budget); done || err != nil {
			return err
		}
		select {
		case <-budget.Done():
			if errors.Is(ctx.Err(), context.Canceled) {
				return ctx.Err()
			}
			return wait.timedOut()
		case <-lastLook.C:
			if err := wait.request(budget); err != nil {
				output.Debug("health wait: the request for a last look failed", "name", w.Name, "error", err)
			}
			// The answer has to be seen in the time that is left.
			ticker.Reset(min(reconcilePollInterval, left/8))
		case <-ticker.C:
		}
	}
}

// lastLookBefore is how long before the end the wait asks the controller to
// look once more: long enough for a render, and short beside the two minutes
// that can lie between two looks.
const lastLookBefore = 30 * time.Second

// movingFor is how long the controller has to report an instance without a
// stuck rollout before such a report is news. It can judge before Kubernetes
// observed the change, and then repeats the old report at its next look, up to
// 15 seconds later.
const movingFor = 20 * time.Second

// healthyWaiter is the state of one wait between its looks.
type healthyWaiter struct {
	HealthyWait
	client *kubernetes.Client

	// seen is the instance as last read, nil before the first read.
	seen *Record
	// readErr is the failure of the last read, nil when it went well.
	readErr error
	// asked says that the request for an unchanged instance was accepted, and
	// answerTo is what the instance had recorded as answered before it.
	asked    bool
	askErr   error
	answerTo *string
	// reconciled says that Ready was True for the awaited generation.
	reconciled bool
	// movingSince is the first of the looks in a row that found the instance
	// judged and not stuck, zero when the last look did not.
	movingSince time.Time
}

// look reads the instance once. done is the good end, an error a bad one.
func (w *healthyWaiter) look(ctx context.Context) (done bool, err error) {
	rec, err := GetRecord(ctx, w.client, w.Name, w.Namespace)
	if err != nil {
		if ctx.Err() == nil {
			w.readErr = err
		}
		output.Debug("health wait: could not read ModuleInstance", "name", w.Name, "error", err)
		return false, nil
	}
	w.readErr = nil
	switch {
	case rec == nil:
		return false, w.end(WaitGone, "the ModuleInstance was deleted while the command waited")
	case rec.Terminating:
		return false, w.end(WaitGone, "the ModuleInstance is being deleted")
	case rec.Generation > w.Generation:
		return false, w.end(WaitChanged, "its spec was changed again while the command waited")
	}
	w.seen = rec
	// No request is answered for it, so this comes first.
	suspended := suspendedFor(rec, w.Generation)
	if suspended {
		marks := ReadNamespaceMarks(ctx, w.client, w.Namespace)
		if !resumed(rec, marks) {
			err := w.end(WaitSuspended, "it is suspended, so the controller does not look at it: "+rec.ReadyFor(w.Generation).Message)
			err.SuspendedBySpec, err.SuspendedByNamespace = rec.Suspend, marks.Suspends()
			return false, err
		}
	}

	if w.Unchanged && !w.asked {
		// A request whose response was lost can be answered already.
		if w.answerTo == nil || rec.LastHandledRequest == *w.answerTo {
			return false, w.askFirst(ctx, rec)
		}
		w.noteAsked()
	}
	if suspended || w.Unchanged && rec.LastHandledRequest == *w.answerTo {
		return false, nil
	}
	return w.judge(rec)
}

// suspendedFor reports that the controller last reported the instance as
// suspended, for the spec of generation.
func suspendedFor(rec *Record, generation int64) bool {
	ready := rec.ReadyFor(generation)
	return ready != nil && ready.Status == ConditionFalse && ready.Reason == reasonSuspended
}

// resumed reports that what suspended rec is gone, so that its report is old:
// the controller has not finished its first look since. The annotation of a
// namespace changes no generation that would tell. Marks that could not be
// read say nothing.
func resumed(rec *Record, marks NamespaceMarks) bool {
	return !rec.Suspend && marks.Namespace != "" && !marks.Suspends()
}

// judge reads the two conditions of an instance whose report counts. A
// reported failure ends the wait only once the version was reconciled; then it
// does so also while a later reconcile runs or fails. The report of a rollout
// that was stuck before does not.
func (w *healthyWaiter) judge(rec *Record) (done bool, err error) {
	ready := rec.ReadyFor(w.Generation)
	switch {
	case w.reconciled:
	case ready.IsTrue():
		w.reconciled = true
		w.say(fmt.Sprintf("waiting until the instance is healthy (timeout %s)", w.Timeout))
	case ready != nil && ready.Status == ConditionFalse:
		return false, w.end(WaitNotReconciled, ConditionTypeReady+": "+ready.Describe())
	case settled(ready):
		return false, w.end(WaitChanged, "the controller does not manage it any more")
	default:
		return false, nil
	}
	healthy := rec.conditionFor(ConditionTypeHealthy, w.Generation)
	if failed(healthy) && (healthy.Reason != health.ReasonProgressDeadlineExceeded || w.moved()) {
		err := w.end(WaitFailed, healthy.Reason+": "+healthy.Message)
		err.Reason = healthy.Reason
		return false, err
	}
	w.noteMoving(healthy)
	if !ready.IsTrue() {
		return false, nil
	}
	empty := len(rec.Inventory.Entries) == 0
	return healthy.IsTrue() || empty && healthy != nil && healthy.Status == ConditionUnknown, nil
}

// moved reports that the instance was without a stuck rollout for long enough.
func (w *healthyWaiter) moved() bool {
	return !w.movingSince.IsZero() && time.Since(w.movingSince) >= movingFor
}

// noteMoving keeps movingSince. A condition that is missing or Unknown does not
// say whether a rollout is stuck.
func (w *healthyWaiter) noteMoving(healthy *Condition) {
	switch {
	case healthy == nil, healthy.Status == ConditionUnknown, failed(healthy):
		w.movingSince = time.Time{}
	case w.movingSince.IsZero():
		w.movingSince = time.Now()
	}
}

// failed reports a Healthy condition that no more waiting turns into True.
func failed(healthy *Condition) bool {
	return healthy != nil && healthy.Status == ConditionFalse &&
		(healthy.Reason == health.ReasonJobFailed || healthy.Reason == health.ReasonProgressDeadlineExceeded)
}

// askFirst sends the request for an instance that the write left unchanged.
// A lost answer leaves it open, so that the next look sends it again; a
// refusal ends the wait, since an earlier report must not pass as the answer.
func (w *healthyWaiter) askFirst(ctx context.Context, rec *Record) error {
	if w.answerTo == nil {
		w.answerTo = &rec.LastHandledRequest
	}
	w.askErr = w.request(ctx)
	switch {
	case w.askErr == nil:
		w.noteAsked()
	case refusedForGood(w.askErr):
		err := w.end(WaitRequestRefused, fmt.Sprintf(
			"nothing changed, and the cluster refused the request to look at the instance again: %v", w.askErr))
		err.Err = w.askErr
		return err
	}
	return nil
}

func (w *healthyWaiter) noteAsked() {
	w.asked = true
	w.say("nothing changed: asked the controller to look at the instance again")
}

// request asks the controller for a reconcile now, with a judgement of the
// health. The annotation stays out of the applied spec document: the next
// apply would remove it there.
func (w *healthyWaiter) request(ctx context.Context) error {
	patch := fmt.Sprintf(`{"metadata":{"annotations":{%q:%q}}}`, annotationReconcileRequestedAt, time.Now().UTC().Format(requestTime))
	_, err := w.client.ResourceClient(ModuleInstanceGVR, w.Namespace).Patch(ctx, w.Name,
		types.MergePatchType, []byte(patch), metav1.PatchOptions{FieldManager: fieldManager})
	return err
}

// annotationReconcileRequestedAt asks the controller to reconcile now: each
// new value starts one reconcile, recorded in status.lastHandledReconcileAt.
const annotationReconcileRequestedAt = "opmodel.dev/reconcile-requested-at"

// requestTime always has its fraction of a second: a value that the controller
// has answered already, such as one of the same second, starts no reconcile.
const requestTime = "2006-01-02T15:04:05.000000000Z07:00"

// refusedForGood reports an answer that another try would get again.
func refusedForGood(err error) bool {
	return !kubernetes.Unanswered(err) && !apierrors.IsConflict(err)
}

func (w *healthyWaiter) say(msg string) {
	if w.Say != nil {
		w.Say(msg)
	}
}

func (w *healthyWaiter) end(end WaitEnd, msg string) *UnhealthyError {
	return &UnhealthyError{End: end, Message: msg}
}

// timedOut says what the wait last knew when its time was over.
func (w *healthyWaiter) timedOut() error {
	err := w.end(WaitTimedOut, fmt.Sprintf("timed out after %s", w.Timeout))
	switch {
	case w.seen == nil && w.readErr != nil:
		err.NeverRead = true
		err.Message += ": the ModuleInstance could not be read"
	case w.seen == nil:
	case w.Unchanged && !w.asked:
		err.Message += fmt.Sprintf(": the request to look at the instance again got no answer: %v", w.askErr)
		err.Err = w.askErr
	case w.Unchanged && w.seen.LastHandledRequest == *w.answerTo:
		err.Message += ": the controller did not answer the request to look at the instance again (it does since controller 1.1.0)"
	case !w.reconciled:
		err.Message += fmt.Sprintf(" waiting for the controller to reconcile generation %d; last %s condition: %s",
			w.Generation, ConditionTypeReady, w.seen.ReadyCondition().Describe())
	default:
		err.Message += "\n  " + w.lastHealth()
	}
	if w.readErr != nil {
		err.Err = w.readErr
		err.Message += fmt.Sprintf("\n  the last read of the ModuleInstance failed: %v", w.readErr)
	}
	return err
}

// lastHealth is what the controller last said about the health.
func (w *healthyWaiter) lastHealth() string {
	healthy := w.seen.conditionFor(ConditionTypeHealthy, w.Generation)
	switch {
	case healthy == nil:
		return "the controller reported no " + ConditionTypeHealthy + " condition for this version"
	case healthy.IsTrue():
		ready := w.seen.ReadyCondition()
		return ConditionTypeReady + ": " + ready.Describe()
	case healthy.Message == "":
		return ConditionTypeHealthy + ": " + healthy.Describe()
	}
	return healthy.Message
}
