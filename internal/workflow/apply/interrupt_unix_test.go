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

// A signal that arrives while the apply prunes, writes the record or waits is
// not lost: the apply says that it was interrupted and fails.
func TestExecute_SignalNearTheEndIsSaid(t *testing.T) {
	cases := map[string]struct {
		verb, resource string
		opts           Options
		want           string
	}{
		"during the prune":        {verb: "delete", resource: "configmaps", want: "interrupted"},
		"during the record write": {verb: "patch", resource: "moduleinstances", want: "everything was applied and recorded before it stopped"},
		"during the wait":         {verb: "get", resource: "configmaps", opts: Options{Wait: true}, want: "the wait for health was not finished"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			logBuf := captureLog(t)
			cluster := newApplyCluster(cliOwnedInstance("demo", "default", "one", "old"), renderedConfigMap("old"))
			applied, sent := false, false
			cluster.dyn.PrependReactor("*", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
				applied = applied || action.GetVerb() == "patch" && action.GetResource().Resource == "configmaps" && !isDryRun(action)
				if !applied || sent || action.GetVerb() != tc.verb || action.GetResource().Resource != tc.resource {
					return false, nil, nil
				}
				// The record write is the status one, and the wait reads
				// what was applied.
				if tc.resource == "moduleinstances" && action.GetSubresource() != "status" {
					return false, nil, nil
				}
				if get, ok := action.(k8stesting.GetAction); ok && tc.verb == "get" && get.GetName() != "one" {
					return false, nil, nil
				}
				sent = true
				require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))
				time.Sleep(200 * time.Millisecond) // signal delivery is asynchronous
				return false, nil, nil
			})

			var err error
			stdout := captureStdout(t, func() {
				err = Execute(context.Background(), cluster.request(tc.opts, "one"))
			})

			require.True(t, sent, "the signal was sent")
			requireExitCode(t, err, opmexit.ExitGeneralError)
			assert.Contains(t, err.Error(), "interrupted")
			assert.Contains(t, err.Error()+logBuf.String(), tc.want)
			assert.NotContains(t, logBuf.String(), "context canceled")
			assert.NotContains(t, stdout, "Instance healthy")
			_, written := cluster.writtenInventory(t)
			assert.True(t, written, "what was applied is recorded")
		})
	}
}
