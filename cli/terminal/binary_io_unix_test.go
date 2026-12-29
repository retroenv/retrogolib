//go:build unix

package terminal

import (
	"context"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
	"golang.org/x/sys/unix"
)

// binaryOutputHelperEnv gives the output path to TestWriteBinaryHelper in the child process.
const binaryOutputHelperEnv = "BINARY_OUTPUT_HELPER_PATH"

// The writer opens the pipe after the read starts. The read must wait for it.
func TestReadBinaryNamedPipe(t *testing.T) {
	name := filepath.Join(t.TempDir(), "data")
	assert.NoError(t, unix.Mkfifo(name, 0o600))

	done := make(chan error, 1)
	go func() {
		time.Sleep(30 * time.Millisecond)
		done <- os.WriteFile(name, []byte{0, 0xff, 0x0a}, 0o600)
	}()

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	data, err := ReadBinary(ctx, name, nil, 3)

	assert.NoError(t, err)
	assert.NoError(t, <-done)
	assert.Equal(t, []byte{0, 0xff, 0x0a}, data)
}

// The writer sends data and then keeps the pipe open. Cancellation must stop the read.
func TestReadBinaryNamedPipeStopsOnCancellation(t *testing.T) {
	name := filepath.Join(t.TempDir(), "data")
	assert.NoError(t, unix.Mkfifo(name, 0o600))

	// With O_RDWR, the open does not wait for a reader.
	writer, err := os.OpenFile(name, os.O_RDWR, 0)
	assert.NoError(t, err)
	defer func() { _ = writer.Close() }()
	_, err = writer.Write([]byte{1})
	assert.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := ReadBinary(ctx, name, nil, 10)
		done <- err
	}()

	// Give the read time to block before the cancellation.
	time.Sleep(50 * time.Millisecond)
	cancel()

	assertStops(t, done, context.Canceled)
}

// No writer opens the pipe. Cancellation must stop the wait for data.
func TestReadBinaryNamedPipeWithoutWriter(t *testing.T) {
	name := filepath.Join(t.TempDir(), "data")
	assert.NoError(t, unix.Mkfifo(name, 0o600))

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	_, err := ReadBinary(ctx, name, nil, 3)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

// TestWriteBinaryHelper runs WriteBinary in a child process with a file size limit of 4 bytes,
// so the write fails after the file exists. The limit must not apply to the other tests.
func TestWriteBinaryHelper(_ *testing.T) {
	path := os.Getenv(binaryOutputHelperEnv)
	if path == "" {
		return
	}

	// Without this, the kernel stops the process at the limit and the write returns no error.
	signal.Ignore(syscall.SIGXFSZ)

	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		os.Exit(3)
	}
	limit.Cur = 4
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		os.Exit(3)
	}

	if err := WriteBinary(io.Discard, path, make([]byte, 4096)); err == nil {
		os.Exit(2)
	}
	os.Exit(0)
}

// TestWriteBinaryRemovesIncompleteFile checks that a failed write returns an error and leaves no
// file, so that a retry can use the path.
func TestWriteBinaryRemovesIncompleteFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.bin")
	cmd := exec.Command(os.Args[0], "-test.run=^TestWriteBinaryHelper$")
	cmd.Env = append(os.Environ(), binaryOutputHelperEnv+"="+path)

	output, err := cmd.CombinedOutput()
	assert.NoError(t, err, string(output))

	_, err = os.Lstat(path)
	assert.ErrorIs(t, err, os.ErrNotExist)
}
