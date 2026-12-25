//go:build unix

package apply

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// SIGINT and SIGTERM during the apply do not kill the process: the apply stops
// sending objects and records what it had applied.
func TestExecute_SignalRecordsWhatWasApplied(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := newApplyCluster()
			cluster.dyn.PrependReactor("patch", "configmaps", func(action k8stesting.Action) (bool, runtime.Object, error) {
				if isDryRun(action) {
					return false, nil, nil
				}
				require.NoError(t, syscall.Kill(os.Getpid(), sig))
				time.Sleep(200 * time.Millisecond) // signal delivery is asynchronous
				return false, nil, nil
			})

			err := Execute(context.Background(), cluster.request(Options{}, "one", "two"))

			requireExitCode(t, err, opmexit.ExitGeneralError)
			entries, written := cluster.writtenInventory(t)
			require.True(t, written)
			assert.Equal(t, []string{"one"}, entryNames(entries))
		})
	}
}
