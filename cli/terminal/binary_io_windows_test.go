package terminal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
	"golang.org/x/sys/windows"
)

// openPipeServer creates a named pipe and returns its name and the end that a writer uses.
func openPipeServer(t *testing.T) (string, *os.File) {
	t.Helper()

	name := fmt.Sprintf(`\\.\pipe\retrogolib-terminal-%d-%s`, os.Getpid(), t.Name())
	path, err := windows.UTF16PtrFromString(name)
	assert.NoError(t, err)

	const bufferSize = 4096
	handle, err := windows.CreateNamedPipe(path, windows.PIPE_ACCESS_OUTBOUND, windows.PIPE_TYPE_BYTE, 1,
		bufferSize, bufferSize, 0, nil)
	assert.NoError(t, err)

	server := os.NewFile(uintptr(handle), name)
	t.Cleanup(func() {
		_ = server.Close()
	})
	return name, server
}

func TestReadBinaryNamedPipe(t *testing.T) {
	name, server := openPipeServer(t)
	done := make(chan error, 1)
	var data []byte
	go func() {
		var err error
		data, err = ReadBinary(t.Context(), name, nil, 3)
		done <- err
	}()

	err := windows.ConnectNamedPipe(windows.Handle(server.Fd()), nil)
	assert.True(t, err == nil || errors.Is(err, windows.ERROR_PIPE_CONNECTED))
	_, err = server.Write([]byte{0, 0xff, 0x0a})
	assert.NoError(t, err)
	assert.NoError(t, server.Close())

	assert.NoError(t, <-done)
	assert.Equal(t, []byte{0, 0xff, 0x0a}, data)
}

// The writer keeps the pipe open and sends no data. A handle without overlapped I/O has no read
// deadline, so cancellation did not stop the read.
func TestReadBinaryNamedPipeStopsOnCancellation(t *testing.T) {
	name, _ := openPipeServer(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := ReadBinary(ctx, name, nil, 3)
		done <- err
	}()

	// Give the read time to block before the cancellation.
	time.Sleep(50 * time.Millisecond)
	cancel()

	assertStops(t, done, context.Canceled)
}
