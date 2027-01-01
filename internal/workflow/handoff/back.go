package handoff

import (
	"context"
	"errors"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// Variables so that tests can be quick; only tests may change them.
var (
	// LetGoWait is how long the controller may take to let go of an instance
	// after a failed move, whatever the timeout of the move is.
	LetGoWait = time.Minute
	// ReturnWait is how long the write that takes an instance back is tried
	// again while the cluster gives no answer.
	ReturnWait = 20 * time.Second
)

// wayBack is the command that takes an instance back.
func wayBack(rec *inventory.Record) string {
	return fmt.Sprintf("opm instance handoff %s -n %s --to cli", rec.Name, rec.Namespace)
}

// goBack ends a move to the controller that failed for reason: it gives the
// instance, which this run moved and which was written as moved, what it said
// before. The cancellation of ctx does not stop it, so that an interrupt leaves
// no instance between its two owners. The error always holds reason. The
// Outcome is nil when the instance is not the CLI's again.
func goBack(ctx context.Context, req Request, moved *inventory.Record, reason error) (*Outcome, error) {
	before := req.Record
	ctx = context.WithoutCancel(ctx)
	req.Say(fmt.Sprintf("the move did not end well, taking %s back", before.Name))

	returning, cancel := context.WithTimeout(ctx, ReturnWait)
	defer cancel()
	back, err := inventory.RestoreHandover(returning, req.Client, moved, before)
	if err != nil {
		return nil, notTakenBack(before, reason, err)
	}
	if back.Generation == before.Generation {
		return nil, notWritten(before, reason)
	}

	last, warning, err := letGo(ctx, req, back)
	done := &Outcome{Record: last, Warning: warning}
	if err == nil || errors.Is(err, inventory.ErrNotLetGo) || !kubernetes.Unanswered(err) {
		reading, cancel := context.WithTimeout(ctx, writeTimeout)
		defer cancel()
		done.Changes = req.Before.compare(reading, req.Client, last)
	}
	if err != nil {
		return done, notLetGo(before, reason, err)
	}
	return done, failed(fmt.Errorf("%w\nThe CLI looks after %s again, with the owner, the ServiceAccount and spec.prune from before", reason, before.Name))
}

// letGo waits until the controller has let go of back and removes its
// finalizer. last is back as last read.
func letGo(ctx context.Context, req Request, back *inventory.Record) (last *inventory.Record, warning string, err error) {
	last, warning, err = inventory.AwaitLetGo(ctx, req.Client, back, LetGoWait, func() {
		req.Say(fmt.Sprintf("waiting for the controller to let go of %s", back.Name))
	})
	if err != nil {
		return back, "", err
	}
	finish, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return last, warning, inventory.ReleaseFinalizer(finish, req.Client, last)
}

// notTakenBack is a failed move after which the instance did not get back what
// it said before.
func notTakenBack(rec *inventory.Record, reason, err error) error {
	switch {
	case apierrors.IsNotFound(err):
		return failed(fmt.Errorf("%w\nInstance %q was deleted in the meantime", reason, rec.Name))
	case errors.Is(err, inventory.ErrInstanceChanged):
		return failed(fmt.Errorf("%w\nIt was not taken back: %w", reason, err))
	case kubernetes.Unanswered(err):
		return &opmexit.ExitError{Code: unansweredCode(err), Err: fmt.Errorf(
			"%w\nThe cluster gave no answer for %s, so the controller may still have %s: %w\nTake it back: %s",
			reason, ReturnWait, rec.Name, err, wayBack(rec))}
	}
	return failed(fmt.Errorf("%w\nThe controller still has %s, because taking it back was refused: %w\nTake it back: %s",
		reason, rec.Name, err, wayBack(rec)))
}

// notLetGo is a failed move after which the CLI is the owner again and the
// finalizer of the controller stays.
func notLetGo(rec *inventory.Record, reason, err error) error {
	switch {
	case apierrors.IsNotFound(err):
		return failed(fmt.Errorf("%w\nInstance %q was deleted in the meantime", reason, rec.Name))
	case errors.Is(err, inventory.ErrInstanceChanged):
		return failed(fmt.Errorf("%w\nThe CLI was the owner of %s again, and then somebody else changed it: %w\n"+
			"The finalizer of the controller stays. Look at who owns the instance now", reason, rec.Name, err))
	case errors.Is(err, inventory.ErrNotLetGo):
		return failed(fmt.Errorf("%w\nThe CLI is the owner of %s again, but %w: it may still be applying it, so its finalizer stays\n"+
			"To finish: %s", reason, rec.Name, err, wayBack(rec)))
	}
	return failed(fmt.Errorf("%w\nThe CLI is the owner of %s again, but the finalizer of the controller is not removed: %w\nTo finish: %s",
		reason, rec.Name, err, wayBack(rec)))
}
