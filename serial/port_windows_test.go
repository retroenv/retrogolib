package serial

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
	"golang.org/x/sys/windows"
)

// Close must cancel pending I/O without a race on the handle. A named pipe
// gives overlapped I/O without a serial device.
func TestCloseStopsPendingIO(t *testing.T) {
	for _, direction := range []string{"read", "write"} {
		t.Run(direction, func(t *testing.T) {
			port := pipePort(t, direction)
			_, writeErr := port.Write(nil)
			assert.NoError(t, writeErr)
			submit := windows.ReadFile
			if direction == "write" {
				submit = windows.WriteFile
			}

			started := make(chan error, 1)
			done := make(chan error, 1)
			go func() {
				_, err := port.transfer(make([]byte, 1<<20),
					func(handle windows.Handle, buf []byte, count *uint32, op *windows.Overlapped) error {
						err := submit(handle, buf, count, op)
						started <- err
						return err
					})
				done <- err
			}()

			select {
			case err := <-started:
				assert.ErrorIs(t, err, windows.ERROR_IO_PENDING)
			case <-time.After(time.Second):
				t.Fatal("I/O did not start")
			}

			closed := make(chan error, 1)
			go func() { closed <- port.Close() }()
			select {
			case err := <-closed:
				assert.NoError(t, err)
			case <-time.After(time.Second):
				t.Fatal("close blocked")
			}

			select {
			case err := <-done:
				assert.ErrorIs(t, err, os.ErrClosed)
			case <-time.After(time.Second):
				t.Fatal("transfer blocked after close")
			}

			assert.NoError(t, port.Close())
			_, writeErr = port.Write(nil)
			assert.ErrorIs(t, writeErr, os.ErrClosed)
			_, err := port.Write([]byte{1})
			assert.ErrorIs(t, err, os.ErrClosed)
			_, err = port.Read(make([]byte, 1))
			assert.ErrorIs(t, err, os.ErrClosed)
			assert.ErrorIs(t, port.SetReadTimeout(time.Second), os.ErrClosed)
			assert.ErrorIs(t, port.ResetInputBuffer(), os.ErrClosed)
		})
	}
}

// An empty read before the deadline must not end Read. The usbser driver
// returns such reads about one timer tick after a read starts.
func TestReadUntilRetriesEarlyEmptyReads(t *testing.T) {
	calls := 0
	n, err := readUntil(time.Now().Add(time.Second), func() (int, error) {
		calls++
		if calls < 4 {
			return 0, nil
		}
		return 3, nil
	})
	assert.NoError(t, err)
	assert.Equal(t, 3, n)
	assert.Equal(t, 4, calls)
}

func TestReadUntilTimeout(t *testing.T) {
	start := time.Now()
	calls := 0
	n, err := readUntil(start.Add(50*time.Millisecond), func() (int, error) {
		calls++
		time.Sleep(5 * time.Millisecond)
		return 0, windows.ERROR_TIMEOUT
	})
	assert.ErrorIs(t, err, ErrTimeout)
	assert.ErrorIs(t, err, os.ErrDeadlineExceeded)
	assert.Equal(t, 0, n)
	assert.True(t, time.Since(start) >= 50*time.Millisecond)
	assert.True(t, calls > 1)
}

// A read error other than a timeout ends the read at once with the bytes
// that arrived.
func TestReadUntilError(t *testing.T) {
	calls := 0
	n, err := readUntil(time.Now().Add(time.Second), func() (int, error) {
		calls++
		return 2, os.ErrClosed
	})
	assert.ErrorIs(t, err, os.ErrClosed)
	assert.Equal(t, 2, n)
	assert.Equal(t, 1, calls)
}

// A past deadline still allows one read, so that a zero timeout polls.
func TestReadUntilPastDeadline(t *testing.T) {
	calls := 0
	_, err := readUntil(time.Now().Add(-time.Second), func() (int, error) {
		calls++
		return 0, nil
	})
	assert.ErrorIs(t, err, ErrTimeout)
	assert.Equal(t, 1, calls)
}

func pipePort(t *testing.T, suffix string) *Port {
	t.Helper()

	name, err := windows.UTF16PtrFromString(fmt.Sprintf(`\\.\pipe\retrogolib-serial-%d-%s`, os.Getpid(), suffix))
	assert.NoError(t, err)
	server, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 4096, 4096, 0, nil)
	assert.NoError(t, err)
	t.Cleanup(func() {
		_ = windows.CloseHandle(server)
	})

	client, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	assert.NoError(t, err)
	return &Port{handle: client}
}
