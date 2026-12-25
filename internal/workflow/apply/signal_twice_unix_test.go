//go:build unix

package apply

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
)

const secondSignalChild = "OPM_TEST_SECOND_SIGNAL"

// The first signal stops the apply; the second ends the process. It runs in a
// child process, since it dies.
func TestExecute_SecondSignalEndsTheProcess(t *testing.T) {
	if os.Getenv(secondSignalChild) != "" {
		withReleasedCLIVersion(t)
		cluster := newApplyCluster()
		cluster.dyn.PrependReactor("patch", "configmaps", func(action k8stesting.Action) (bool, runtime.Object, error) {
			if isDryRun(action) {
				return false, nil, nil
			}
			for range 2 {
				require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGINT))
				time.Sleep(300 * time.Millisecond)
			}
			return false, nil, nil
		})
		_ = Execute(context.Background(), cluster.request(Options{}, "one"))
		return
	}
	cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestExecute_SecondSignalEndsTheProcess$")
	cmd.Env = append(os.Environ(), secondSignalChild+"=1")

	err := cmd.Run()

	var exit *exec.ExitError
	require.True(t, errors.As(err, &exit), "the child was ended: %v", err)
	status, ok := exit.Sys().(syscall.WaitStatus)
	require.True(t, ok)
	assert.True(t, status.Signaled())
	assert.Equal(t, syscall.SIGINT, status.Signal())
}
