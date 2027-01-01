package handoff

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// pollInterval is how often the instance is read while the controller applies
// it.
const pollInterval = 500 * time.Millisecond

// What the controller reports when it does not go on by itself, and when it may
// not look at the objects.
const (
	conditionStalled          = "Stalled"
	conditionDrifted          = "Drifted"
	reasonSuspended           = "Suspended"
	reasonDriftCheckForbidden = "DriftCheckForbidden"
	// reasonNotTakenOver: the cluster refuses the controller the objects for
	// good. Controllers up to 1.6.1 do not say it.
	reasonNotTakenOver = "NotTakenOver"
)

// notOursError is the end of a wait for an instance that is gone or that somebody
// else has moved: there is nothing to take back.
type notOursError struct{ error }

// awaitApplied waits until the controller reports that it has applied the
// generation of rec, and no object names the CLI any more that did before.
// inventory.WaitForReconcile does not do: it ends at each failed try, and the
// controller tries again. It does not wait for the health of the objects, so
// that an instance that was not healthy can move. The error is the reason
// alone, and a *notOursError when the instance is no longer the one that was moved.
func awaitApplied(ctx context.Context, req Request, rec *inventory.Record) (*inventory.Record, error) {
	timeout := inventory.ResolveTimeout(req.Timeout)
	budget, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	w := applyWait{last: rec, behind: req.Before.namingCLI()}
	for first := true; ; first = false {
		done, err := w.look(budget, req, rec)
		if done || err != nil {
			return w.last, err
		}
		if first {
			req.Say(fmt.Sprintf("waiting for the controller to apply %s (timeout %s)", rec.Name, timeout))
		}
		select {
		case <-budget.Done():
			if errors.Is(ctx.Err(), context.Canceled) {
				return nil, fmt.Errorf("interrupted: the controller had not reported yet that it applied %s", rec.Name)
			}
			return nil, fmt.Errorf("the controller did not apply %s within %s\n%s", rec.Name, timeout, w.describe(rec))
		case <-ticker.C:
		}
	}
}

// applyWait is what a wait for the controller knows.
type applyWait struct {
	// last is the instance as last read, readErr the failure of the reads
	// since.
	last    *inventory.Record
	readErr error
	// reported says that the controller reported success in last.
	reported bool
	// behind are the objects that named the CLI when they were last read.
	behind []k8sinventory.Entry
	// told is the reason of the last failure that the user was told of.
	told string
}

// look reads the instance, and the objects once the controller reports
// success.
func (w *applyWait) look(ctx context.Context, req Request, moved *inventory.Record) (done bool, err error) {
	now, err := inventory.GetRecord(ctx, req.Client, moved.Name, moved.Namespace)
	if err != nil {
		w.notRead(ctx, err)
		return false, nil
	}
	if w.reported, err = judge(moved, now); err != nil {
		return false, err
	}
	w.last, w.readErr = now, nil
	if !w.reported {
		w.tellFailure(req, moved)
		return false, nil
	}
	behind := stillNamingCLI(ctx, req.Client, trackedBy(now, w.behind))
	select {
	case <-ctx.Done(): // reads that were cut off say nothing
		return false, nil
	default:
		w.behind = behind
		return len(behind) == 0, nil
	}
}

// notRead keeps the failure of a read, unless the end of the wait caused it.
func (w *applyWait) notRead(ctx context.Context, err error) {
	if ctx.Err() == nil {
		w.readErr = err
		output.Debug("the instance could not be read while waiting for the controller", "error", err)
	}
}

// tellFailure tells of a failed try of the controller, which tries again by
// itself: somebody who watches need not wait for the end to see why.
func (w *applyWait) tellFailure(req Request, moved *inventory.Record) {
	ready := w.last.ReadyFor(moved.Generation)
	if ready != nil && ready.Status == inventory.ConditionFalse && ready.Reason != w.told {
		w.told = ready.Reason
		req.Say(fmt.Sprintf("the controller reports %s and tries again: %s", ready.Reason, ready.Message))
	}
}

// describe says how far the controller came with moved.
func (w *applyWait) describe(moved *inventory.Record) string {
	var text string
	switch ready := w.last.ReadyFor(moved.Generation); {
	case w.reported && len(w.behind) > 0:
		names := make([]string, 0, len(w.behind))
		for _, e := range w.behind {
			names = append(names, e.Kind+" "+e.Name)
		}
		text = "It reported success, but these objects still name the CLI as their manager: " + strings.Join(names, ", ")
	case ready == nil:
		text = "It reported nothing about this move. Look whether the controller runs"
	default:
		text = "It said last: " + ready.Describe()
	}
	if w.readErr != nil {
		text += fmt.Sprintf("\nThe instance could not be read since: %v", w.readErr)
	}
	return text
}

// judge reads what the controller says of the generation of moved. applied
// says that it reports success; the error is why it does not go on.
func judge(moved, now *inventory.Record) (applied bool, err error) {
	switch {
	case now == nil, now.UID != moved.UID:
		return false, &notOursError{fmt.Errorf("instance %q was deleted while this command waited for the controller", moved.Name)}
	case now.Terminating:
		return false, &notOursError{fmt.Errorf("instance %q is being deleted", moved.Name)}
	case inventory.ResolveOwnership(now) != inventory.ModeControllerOwned:
		return false, &notOursError{fmt.Errorf("somebody else changed the owner of %s to %q while this command waited for the controller: this command left it so",
			moved.Name, now.Owner)}
	}
	ready := now.ReadyFor(moved.Generation)
	if ready.IsTrue() {
		// Nothing to apply is a success as well. Only this condition tells
		// that the account could not have applied anything.
		drifted := now.FindCondition(conditionDrifted)
		if drifted != nil && drifted.Status == inventory.ConditionUnknown && drifted.Reason == reasonDriftCheckForbidden && !now.Stale(drifted) {
			return false, fmt.Errorf("the controller may not change the objects of %s: %s: %s", moved.Name, drifted.Reason, drifted.Message)
		}
		return true, nil
	}
	if stalled := now.FindCondition(conditionStalled); stalled.IsTrue() && !now.Stale(stalled) {
		return false, gaveUp(moved, stalled)
	}
	if ready != nil && ready.Status == inventory.ConditionFalse && (ready.Reason == reasonSuspended || ready.Reason == reasonNotTakenOver) {
		return false, gaveUp(moved, ready)
	}
	return false, nil
}

func gaveUp(rec *inventory.Record, said *inventory.Condition) error {
	return fmt.Errorf("the controller could not apply %s: %s: %s", rec.Name, said.Reason, said.Message)
}

func whatNext(rec *inventory.Record) string {
	return fmt.Sprintf("See it with: opm instance status %s -n %s\nTake it back: %s", rec.Name, rec.Namespace, wayBack(rec))
}
