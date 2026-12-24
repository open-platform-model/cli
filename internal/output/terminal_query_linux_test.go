package output

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const ptyChildEnv = "OPM_TEST_PTY_CHILD"

// openPTY returns both ends of a new pseudo-terminal.
func openPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip("no pseudo-terminal:", err)
	}
	t.Cleanup(func() { _ = master.Close() })

	var unlock, number int32
	for request, arg := range map[uintptr]*int32{syscall.TIOCSPTLCK: &unlock, syscall.TIOCGPTN: &number} {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), request, uintptr(unsafe.Pointer(arg)))
		require.Zero(t, errno)
	}
	slave, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = slave.Close() })
	return master, slave
}

// The test binary is run again on a pseudo-terminal that answers nothing, as
// a CI pty does. Loading this package and logging must neither ask the
// terminal for its colors nor wait for them.
func TestLogger_AsksTheTerminalNothing(t *testing.T) {
	if os.Getenv(ptyChildEnv) != "" {
		SetupLogging(LogConfig{})
		Info("ready")
		return
	}
	master, slave := openPTY(t)

	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestLogger_AsksTheTerminalNothing$")
	child.Env = append(os.Environ(), ptyChildEnv+"=1", "TERM=xterm-256color", "CI=", "NO_COLOR=")
	child.Stdin, child.Stdout, child.Stderr = slave, slave, slave
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}

	var out bytes.Buffer
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(&out, master) // ends with an error once the slave is closed
		close(done)
	}()

	start := time.Now()
	require.NoError(t, child.Run())
	took := time.Since(start)
	require.NoError(t, slave.Close())
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the pseudo-terminal did not close")
	}

	assert.Contains(t, out.String(), "ready")
	assert.Contains(t, out.String(), "\x1b[", "a terminal still gets color")
	assert.NotContains(t, out.String(), "\x1b]11;?", "the background color is not asked")
	assert.NotContains(t, out.String(), "\x1b]10;?", "the foreground color is not asked")
	assert.Less(t, took, 4*time.Second)
}
