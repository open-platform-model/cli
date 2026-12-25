package inventory

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// reasonManagedExternally is the reason of the Ready condition with which the
// controller acknowledges that an instance is not its to apply.
const reasonManagedExternally = "ManagedExternally"

// handoverPoll is how often the record is read again while the controller's
// acknowledgement is awaited. HandoverGrace is how long it is awaited for an
// instance the controller never took over. Variables so that tests can be
// quick; only tests may change them.
var (
	handoverPoll  = 200 * time.Millisecond
	HandoverGrace = 10 * time.Second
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

// AwaitHandover returns when the list of objects of an instance the CLI owns
// can be read: an apply of the controller, begun before the owner changed, may
// still be writing objects and the list. read gives the record anew.
//
// Nothing is waited for when the instance is controller-managed, when it is
// acknowledged, and when no controller runs. An instance the controller took
// over is awaited for timeout; one it never took over for HandoverGrace. When
// the wait ends without an answer, an instance the controller took over and
// never acknowledged is an error, and nothing may be deleted on its list; any
// other goes on with a warning. waiting is called once before the first wait.
func AwaitHandover(ctx context.Context, client *kubernetes.Client, read func(context.Context) (*Record, error),
	timeout time.Duration, waiting func(),
) (warning string, err error) {
	start := time.Now()
	for first := true; ; first = false {
		rec, err := read(ctx)
		// A record that cannot be read or is gone is the caller's to report.
		if err != nil || rec == nil || ResolveOwnership(rec) == ModeControllerOwned || rec.handoverAcknowledged() {
			return "", nil //nolint:nilerr // the caller reads again and reports it
		}
		tookOver := slices.Contains(rec.Finalizers, CleanupFinalizer)
		if first {
			if !mayBeApplying(ctx, client, tookOver) {
				return "", nil
			}
			waiting()
		}
		limit := HandoverGrace
		if tookOver {
			limit = ResolveTimeout(timeout)
		}
		if time.Since(start) >= limit {
			return unanswered(rec, tookOver, limit)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(handoverPoll):
		}
	}
}

// mayBeApplying reports whether a controller of the cluster could be applying
// an instance: one runs, or cannot be told to be missing.
func mayBeApplying(ctx context.Context, client *kubernetes.Client, tookOver bool) bool {
	switch presence, _ := FindController(ctx, client); presence {
	case ControllerAbsent, ControllerScaledToZero:
		return false
	case ControllerNotFound:
		// It may run outside the cluster, which only the instances it took
		// over can show.
		return tookOver
	case ControllerAssumed:
	}
	return true
}

// unanswered is the end of a wait the controller did not answer.
func unanswered(rec *Record, tookOver bool, after time.Duration) (warning string, err error) {
	ready := rec.ReadyCondition()
	if tookOver && (ready == nil || ready.Reason != reasonManagedExternally) {
		return "", fmt.Errorf("the controller has not acknowledged within %s that instance %q in namespace %q is no longer its to apply, "+
			"so an apply of it may still be under way; nothing was deleted\n"+
			"Check the controller and run the command again. If it cannot run, scale it to zero first", after, rec.Name, rec.Namespace)
	}
	return fmt.Sprintf("the controller did not answer within %s; going on with the recorded list of objects", after), nil
}
