//go:build unix

package instance

import (
	"context"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/output"
)

// An interrupt while delete waits for the controller is said, and nothing is
// deleted.
func TestDelete_InterruptDuringTheWait(t *testing.T) {
	client, fake := fakeClusterClient(append(runningControllerObjects(), handedOver(t, "Progressing", 1, true, "first"), ownedConfigMap("first"))...)
	reads := 0
	fake.PrependReactor("get", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		reads++
		if reads == 2 {
			require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGINT))
			time.Sleep(200 * time.Millisecond) // signal delivery is asynchronous
		}
		return false, nil, nil
	})

	var err error
	captureOutput(t, func() {
		err = confirmAndDelete(context.Background(), client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
			deleteFlags{SkipConfirm: true, Timeout: 3 * time.Second}, strings.NewReader(""), output.InstanceLogger("demo"))
	})

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, err.Error(), "interrupted")
	assert.Contains(t, err.Error(), "nothing was deleted")
	for _, a := range fake.Actions() {
		assert.NotEqual(t, "delete", a.GetVerb())
	}
}
