//go:build unix

package apply

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// An interrupt during the second build ends the command before the spec is
// written, whether the build stops for it or still ends.
func TestExecute_InterruptedDuringTheSecondBuild(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		for name, stops := range map[string]bool{"the build stops": true, "the build still ends": false} {
			t.Run(sig.String()+", "+name, func(t *testing.T) {
				// The signal reaches this process, which must outlive an apply
				// that does not handle it.
				caught := make(chan os.Signal, 2)
				signal.Notify(caught, sig)
				t.Cleanup(func() { signal.Stop(caught) })
				a := newFilesApply(t, controllerCluster(false), objects(web(limitMemory)), objects(web(nil)))
				a.during = func(ctx context.Context) {
					assert.NoError(t, syscall.Kill(os.Getpid(), sig))
					select {
					case <-ctx.Done():
					case <-time.After(5 * time.Second):
						t.Error("the build is not told of the interrupt")
					}
					if stops {
						a.fails = ctx.Err()
					}
				}

				said, err := a.run()

				assert.Equal(t, 1, a.builds)
				requireExitCode(t, err, opmexit.ExitGeneralError)
				assert.Empty(t, a.cluster.writes(), "the spec is not written")
				assert.Contains(t, said, "interrupted")
				assert.NotContains(t, said, "context canceled")
				assert.NotRegexp(t, `(?i)cannot (say|tell)`, said, "an interrupt is no build that failed")
			})
		}
	}
}
