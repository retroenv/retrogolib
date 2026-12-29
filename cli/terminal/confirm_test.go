//go:build linux

package terminal

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
	"golang.org/x/sys/unix"
)

func TestTerminalConfirmationStopsOnCancellation(t *testing.T) {
	_, slave := openTestTerminal(t)
	ctx, cancel := context.WithCancel(t.Context())
	read := Confirmation(ctx, slave)
	assert.NotNil(t, read)

	done := make(chan error, 1)
	go func() {
		_, err := read()
		done <- err
	}()

	// Give the read time to block before the cancellation.
	time.Sleep(50 * time.Millisecond)
	cancel()

	assertStops(t, done, context.Canceled)
}

func TestIsTerminalNeedsTerminal(t *testing.T) {
	_, slave := openTestTerminal(t)
	assert.True(t, IsTerminal(slave))

	null, err := os.Open(os.DevNull)
	assert.NoError(t, err)
	defer func() { _ = null.Close() }()
	assert.False(t, IsTerminal(null))
	assert.Nil(t, Confirmation(t.Context(), null))
}

// openTestTerminal opens a pseudo terminal and returns both files. The second file is the terminal
// that a program uses. The test writes the user input to the first file.
func openTestTerminal(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	assert.NoError(t, err)
	master := os.NewFile(uintptr(fd), "/dev/ptmx")
	t.Cleanup(func() {
		_ = master.Close()
	})

	// Unlock the second file and get its number.
	assert.NoError(t, unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0))
	number, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	assert.NoError(t, err)

	name := fmt.Sprintf("/dev/pts/%d", number)
	slave, err := os.OpenFile(name, os.O_RDWR|unix.O_NOCTTY, 0)
	assert.NoError(t, err)
	t.Cleanup(func() {
		_ = slave.Close()
	})

	return master, slave
}

// Separate readers could consume the next answer before the second prompt.
func TestConsecutiveConfirmations(t *testing.T) {
	master, slave := openTestTerminal(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	read := Confirmation(ctx, slave)
	_, err := master.WriteString("yes\nno\n")
	assert.NoError(t, err)

	for _, want := range []string{"yes\n", "no\n"} {
		answer, err := read()
		assert.NoError(t, err)
		assert.Equal(t, want, answer)
	}
}
