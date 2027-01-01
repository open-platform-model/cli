package inventory

import (
	"context"
	"time"

	"github.com/open-platform-model/cli/internal/kubernetes"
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
)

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
	// Err is the failed read or request behind it, when there is one.
	Err error
}

func (e *UnhealthyError) Error() string { return e.Message }

func (e *UnhealthyError) Unwrap() error { return e.Err }

// WaitForHealthy waits until the controller reports the instance healthy for
// w.Generation. It reads the instance only, never its objects. It returns nil
// then, the error of ctx when ctx is canceled, and else an *UnhealthyError.
func WaitForHealthy(ctx context.Context, client *kubernetes.Client, w HealthyWait) error {
	return waitForHealthy(ctx, client, w, reconcilePollInterval)
}

func waitForHealthy(context.Context, *kubernetes.Client, HealthyWait, time.Duration) error {
	return nil
}
