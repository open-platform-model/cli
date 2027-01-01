package handoff

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// pollInterval is how often the instance is read while the controller applies
// it.
const pollInterval = 500 * time.Millisecond

// What the controller reports when it does not go on by itself.
const (
	conditionStalled = "Stalled"
	reasonSuspended  = "Suspended"
)

// awaitApplied waits until the controller reports that it has applied the
// generation of rec. inventory.WaitForReconcile does not do: it ends at each
// failed try, and the controller tries again. It does not wait for the health
// of the objects, so that an instance that was not healthy can move.
func awaitApplied(ctx context.Context, req Request, rec *inventory.Record) (*inventory.Record, error) {
	timeout := inventory.ResolveTimeout(req.Timeout)
	budget, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	last, said := rec, false
	var readErr error
	for {
		now, err := inventory.GetRecord(budget, req.Client, rec.Name, rec.Namespace)
		if err == nil {
			readErr = nil
			done, err := judge(rec, now)
			if done || err != nil {
				return now, err
			}
			last = now
		} else if budget.Err() == nil {
			readErr = err
			output.Debug("the instance could not be read while waiting for the controller", "name", rec.Name, "error", err)
		}
		if !said {
			said = true
			req.Say(fmt.Sprintf("waiting for the controller to apply %s (timeout %s)", rec.Name, timeout))
		}
		select {
		case <-budget.Done():
			if errors.Is(ctx.Err(), context.Canceled) {
				return nil, failed(fmt.Errorf("interrupted: the controller looks after %s now and has not reported yet that it applied it\n%s",
					rec.Name, whatNext(rec)))
			}
			return nil, failed(fmt.Errorf("the controller looks after %s now and did not apply it within %s\nIt said last: %s%s\n%s",
				rec.Name, timeout, last.ReadyCondition().Describe(), lastRead(readErr), whatNext(rec)))
		case <-ticker.C:
		}
	}
}

// judge reads what the controller says of the generation of moved. done is the
// good end, an error a bad one.
func judge(moved, now *inventory.Record) (done bool, err error) {
	switch {
	case now == nil, now.UID != moved.UID:
		return false, failed(fmt.Errorf("instance %q was deleted while this command waited for the controller", moved.Name))
	case now.Terminating:
		return false, failed(fmt.Errorf("instance %q is being deleted", moved.Name))
	case inventory.ResolveOwnership(now) != inventory.ModeControllerOwned:
		return false, failed(fmt.Errorf("somebody else changed the owner of %s to %q while this command waited for the controller: this command left it so",
			moved.Name, now.Owner))
	}
	ready := now.ReadyFor(moved.Generation)
	if ready.IsTrue() {
		return true, nil
	}
	if stalled := now.FindCondition(conditionStalled); stalled.IsTrue() && !now.Stale(stalled) {
		return false, gaveUp(moved, stalled)
	}
	if ready != nil && ready.Status == inventory.ConditionFalse && ready.Reason == reasonSuspended {
		return false, gaveUp(moved, ready)
	}
	return false, nil
}

func gaveUp(rec *inventory.Record, said *inventory.Condition) error {
	return failed(fmt.Errorf("the controller looks after %s now and cannot apply it: %s: %s\n%s",
		rec.Name, said.Reason, said.Message, whatNext(rec)))
}

func whatNext(rec *inventory.Record) string {
	return fmt.Sprintf("See it with: opm instance status %s -n %s\nTake it back: opm instance handoff %s -n %s --to cli",
		rec.Name, rec.Namespace, rec.Name, rec.Namespace)
}

func lastRead(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("\nThe instance could not be read since: %v", err)
}
