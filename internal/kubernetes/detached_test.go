package kubernetes

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// The limit of a detached request starts when the caller cancels, not before.
func TestDetached_TheLimitStartsAtTheCancel(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	ctx, done := Detached(parent, 20*time.Millisecond)
	defer done()

	time.Sleep(60 * time.Millisecond)
	assert.NoError(t, ctx.Err(), "no limit while the caller has not canceled")

	cancel()
	assert.NoError(t, ctx.Err(), "the request outlives the cancel")
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("the request never ended")
	}
}
