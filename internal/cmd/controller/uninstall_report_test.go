package controllercmd

import (
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A successful uninstall says what stays and how to see it.
func TestReportUninstalled_SaysWhatStays(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w
	reportUninstalled(3, 4, 0)
	os.Stdout, os.Stderr = stdout, stderr
	require.NoError(t, w.Close())
	out, err := io.ReadAll(r)
	require.NoError(t, err)

	assert.Contains(t, string(out), "your Platform and your instances stay")
	assert.Contains(t, string(out), "kubectl get platform,moduleinstance -A")
}
