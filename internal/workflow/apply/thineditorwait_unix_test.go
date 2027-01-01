//go:build unix

package apply

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

const noWaitSignalChild = "OPM_TEST_NO_WAIT_SIGNAL"

// The spec is written and the controller goes on with it, so an interrupt ends
// the wait in words.
func TestThinEditor_AnInterruptDuringTheWaitIsSaid(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			// Without a handler of the command, the signal would end the
			// test and not fail it.
			arrived := make(chan os.Signal, 1)
			signal.Notify(arrived, sig)
			defer signal.Stop(arrived)
			m := newManagedInstance(t)
			m.written = m.unhealthy
			m.onLook = func(look int) error {
				if look == 1 {
					require.NoError(t, syscall.Kill(os.Getpid(), sig))
					<-arrived
					time.Sleep(50 * time.Millisecond) // the command gets it beside the test
				}
				return nil
			}

			start := time.Now()
			stdout, logged, err := m.apply(Options{Wait: true, Timeout: time.Minute})

			requireExitCode(t, err, opmexit.ExitGeneralError)
			assert.Less(t, time.Since(start), 10*time.Second)
			assert.Contains(t, err.Error(), "interrupted")
			assert.Contains(t, err.Error(), "written")
			assert.Regexp(t, `controller (goes|will go) on`, err.Error())
			assert.NotContains(t, logged+err.Error(), "context canceled")
			assert.Empty(t, stdout, "no success is printed")
		})
	}
}

// Without --wait a signal ends the process, as before. It runs in a child
// process, since it dies.
func TestThinEditor_WithoutWaitASignalEndsTheProcess(t *testing.T) {
	if os.Getenv(noWaitSignalChild) != "" {
		m := newManagedInstance(t)
		m.onLook = func(int) error {
			require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGINT))
			time.Sleep(5 * time.Second)
			return nil
		}
		m.apply(Options{Timeout: time.Second})
		return
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestThinEditor_WithoutWaitASignalEndsTheProcess$")
	cmd.Env = append(os.Environ(), noWaitSignalChild+"=1")

	err := cmd.Run()

	var exit *exec.ExitError
	require.True(t, errors.As(err, &exit), "the child was ended: %v", err)
	status, ok := exit.Sys().(syscall.WaitStatus)
	require.True(t, ok)
	assert.True(t, status.Signaled())
	assert.Equal(t, syscall.SIGINT, status.Signal())
}
