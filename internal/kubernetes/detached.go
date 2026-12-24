package kubernetes

import (
	"context"
	"time"
)

// Detached is ctx for a request that must finish although the caller cancels:
// it ends only grace after ctx does, and has no limit until then. The caller
// calls the returned function when the request is done.
func Detached(ctx context.Context, grace time.Duration) (context.Context, context.CancelFunc) {
	detached, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() {
		timer := time.AfterFunc(grace, cancel)
		context.AfterFunc(detached, func() { timer.Stop() })
	})
	return detached, func() {
		stop()
		cancel()
	}
}
