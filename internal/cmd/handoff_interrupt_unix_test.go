//go:build unix

package cmd

import (
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

// Ctrl-C while the command waits for the controller ends it in words. The
// instance has one owner, and the same command finishes the move.
func TestHandoff_InterruptedDuringTheWait(t *testing.T) {
	// The signal reaches this process, which must outlive a command that
	// does not handle it.
	caught := make(chan os.Signal, 2)
	signal.Notify(caught, syscall.SIGINT, syscall.SIGTERM)
	t.Cleanup(func() { signal.Stop(caught) })

	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		for _, direction := range []struct{ to, owner string }{
			{"controller", inventory.OwnerCLI}, {"cli", inventory.OwnerController},
		} {
			t.Run(sig.String()+" to "+direction.to, func(t *testing.T) {
				c := newShopCluster(t, direction.owner)
				c.controller = then(c.progressing, func() {
					assert.NoError(t, syscall.Kill(os.Getpid(), sig))
					time.Sleep(200 * time.Millisecond) // signal delivery is asynchronous
				})

				start := time.Now()
				code, said := c.handoff("--to", direction.to, "--timeout", "30s")

				assert.Equal(t, opmexit.ExitGeneralError, code, said)
				assert.Contains(t, said, "interrupted")
				assert.NotContains(t, said, "context canceled")
				assert.Less(t, time.Since(start), 20*time.Second)
				assert.Contains(t, []any{"cli", "controller"}, c.spec()["owner"])
				if direction.to == "cli" {
					assert.Equal(t, "cli", c.spec()["owner"])
					assert.Contains(t, c.finalizers(), inventory.CleanupFinalizer, "the controller has not let go")
				}

				c.controller = then(c.applied)
				if direction.to == "cli" {
					c.controller = then(c.letGo)
				}
				code, said = c.handoff("--to", direction.to, "--timeout", "30s")
				assert.Equal(t, 0, code, said)
				assert.Equal(t, direction.to, c.spec()["owner"])
			})
		}
	}
}
