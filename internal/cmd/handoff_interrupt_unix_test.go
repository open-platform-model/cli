//go:build unix

package cmd

import (
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

// interrupts returns a step in which somebody presses Ctrl-C, or sends sig.
func interrupts(t *testing.T, sig syscall.Signal) func() {
	t.Helper()
	// The signal reaches this process, which must outlive a command that
	// does not handle it.
	caught := make(chan os.Signal, 2)
	signal.Notify(caught, sig)
	t.Cleanup(func() { signal.Stop(caught) })
	return func() {
		assert.NoError(t, syscall.Kill(os.Getpid(), sig))
		time.Sleep(200 * time.Millisecond) // signal delivery is asynchronous
	}
}

// Ctrl-C takes the instance back before the command ends, whenever it comes.
func TestHandoff_InterruptedOnTheWayToTheController(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		for name, prepare := range map[string]func(c *shopCluster, interrupt func()){
			"during the write": func(c *shopCluster, interrupt func()) { c.beforePatch = then(interrupt) },
			"during the wait":  func(c *shopCluster, interrupt func()) { c.controller = then(c.progressing, interrupt) },
		} {
			t.Run(sig.String()+" "+name, func(t *testing.T) {
				c := newShopCluster(t, inventory.OwnerCLI)
				before := c.spec()
				prepare(c, interrupts(t, sig))

				start := time.Now()
				code, said := c.handoff(toController...)

				c.assertTakenBack(before, code, said)
				assert.Contains(t, said, "interrupted")
				assert.NotContains(t, said, "context canceled")
				assert.Less(t, time.Since(start), soon)

				c.controller = then(c.progressing, c.applied)
				code, said = c.handoff(toController...)
				assert.Equal(t, 0, code, said)
				assert.Equal(t, movedSpec(), c.spec())
			})
		}
	}
}

// Nothing is written yet, so there is nothing to take back.
func TestHandoff_InterruptedDuringTheChecks(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.applied)
	interrupt := interrupts(t, syscall.SIGINT)
	c.answer = func(method, path string) int {
		if method == dryRunPatch && path == shopDeployment {
			interrupt()
		}
		return 0
	}

	code, said := c.handoff(toController...)

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	c.assertNothingWritten(said)
	assert.Contains(t, said, "interrupted")
	assert.NotContains(t, said, "context canceled")
}

// What the account may do is not known then, so no YAML claims to give it what
// it lacks.
func TestHandoff_InterruptedWhileItAsksForRights(t *testing.T) {
	c := newRightsCluster(t)
	interrupt := interrupts(t, syscall.SIGINT)
	// The command asks several questions at once, and a second interrupt would
	// end the process.
	var once sync.Once
	c.answer = func(_, path string) int {
		if strings.HasSuffix(path, namespaceReviews) {
			once.Do(interrupt)
		}
		return 0
	}

	code, said := c.handoff(toController...)

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	c.assertNothingWritten(said)
	assert.Contains(t, said, "interrupted")
	assert.NotContains(t, said, "context canceled")
}

// An interrupt ends the wait for the controller, and nothing after it.
func TestHandoff_InterruptedWhileAFailedMoveIsTakenBack(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	before := c.spec()
	c.controller = then(c.progressing, c.stalled)
	c.onReturn = then(c.silent, interrupts(t, syscall.SIGINT), c.silent, c.letGo)

	code, said := c.handoff(toController...)

	c.assertTakenBack(before, code, said)
	assert.Empty(t, c.controller, "the controller has let go")
	assert.Contains(t, said, "ResolutionFailed")
	assert.NotContains(t, said, "context canceled")
}

// The controller had it before this run.
func TestHandoff_InterruptedSecondRun(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerController)
	c.edit("spec", nil) // the controller has not seen this generation
	c.controller = then(c.progressing, interrupts(t, syscall.SIGINT))
	c.controllerBusy = true

	code, said := c.handoff("--to", "controller", "--timeout", "30s")

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Contains(t, said, "interrupted")
	assert.Contains(t, said, wayBack)
	assert.Empty(t, c.writes)
}

// The CLI has the instance then, and the same command finishes it.
func TestHandoff_InterruptedOnTheWayToTheCLI(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerController)
			c.controller = then(c.progressing, interrupts(t, sig))

			start := time.Now()
			code, said := c.handoff("--to", "cli", "--timeout", "30s")

			assert.Equal(t, opmexit.ExitGeneralError, code, said)
			assert.Contains(t, said, "interrupted")
			assert.NotContains(t, said, "context canceled")
			assert.Less(t, time.Since(start), soon)
			assert.Equal(t, "cli", c.spec()["owner"])
			assert.Contains(t, c.finalizers(), inventory.CleanupFinalizer, "the controller has not let go")

			c.controller = then(c.letGo)
			code, said = c.handoff("--to", "cli", "--timeout", "30s")
			assert.Equal(t, 0, code, said)
			assert.Equal(t, "cli", c.spec()["owner"])
		})
	}
}
