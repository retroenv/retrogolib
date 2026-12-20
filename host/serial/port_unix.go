//go:build linux || darwin

package serial

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

// Port is an open serial port. Read, Write, and Close can run at the same
// time in different goroutines. Close stops a blocked Read or Write.
type Port struct {
	closed  atomic.Bool
	file    *os.File
	readMu  sync.Mutex
	timeout atomic.Int64
}

// Close releases the exclusive lock and closes the port. It stops a blocked
// Read or Write. A second call returns nil.
func (p *Port) Close() error {
	if p.closed.Swap(true) {
		return nil
	}
	_ = p.rawControl(func(fd int) error {
		return unix.IoctlSetInt(fd, unix.TIOCNXCL, 0)
	})
	if err := p.file.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		return fmt.Errorf("closing serial port: %w", err)
	}
	return nil
}

// Read reads the available data, at least one byte. It returns ErrTimeout
// when no data arrives in the read timeout. An empty buf returns at once.
// Other reads wait for the active read before their timeout starts.
func (p *Port) Read(buf []byte) (int, error) {
	if p.closed.Load() {
		return 0, os.ErrClosed
	}
	if len(buf) == 0 {
		return 0, nil
	}

	// A file deadline also applies to a read that is in progress.
	p.readMu.Lock()
	defer p.readMu.Unlock()

	deadline := time.Now().Add(time.Duration(p.timeout.Load()))
	if err := p.file.SetReadDeadline(deadline); err != nil {
		return 0, fmt.Errorf("setting read deadline: %w", err)
	}
	n, err := p.file.Read(buf)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return n, ErrTimeout
	}
	if err != nil {
		return n, fmt.Errorf("reading serial port: %w", err)
	}
	return n, nil
}

// ResetInputBuffer discards the received data that was not read.
func (p *Port) ResetInputBuffer() error {
	return p.control(flushInput)
}

// SetReadTimeout sets the longest time that Read waits for the first byte.
func (p *Port) SetReadTimeout(timeout time.Duration) error {
	if err := validateTimeout(timeout); err != nil {
		return err
	}
	if p.closed.Load() {
		return os.ErrClosed
	}
	p.timeout.Store(int64(timeout))

	return nil
}

// Write writes all of buf. It returns an error if it cannot write all bytes.
func (p *Port) Write(buf []byte) (int, error) {
	if p.closed.Load() {
		return 0, os.ErrClosed
	}
	n, err := p.file.Write(buf)
	if err != nil {
		return n, fmt.Errorf("writing serial port: %w", err)
	}
	return n, nil
}

// control runs fn with the descriptor. The runtime keeps the descriptor
// open while fn runs, thus fn cannot use a reused descriptor.
func (p *Port) control(fn func(fd int) error) error {
	if p.closed.Load() {
		return os.ErrClosed
	}
	return p.rawControl(fn)
}

func (p *Port) rawControl(fn func(fd int) error) error {
	conn, err := p.file.SyscallConn()
	if err != nil {
		return fmt.Errorf("getting descriptor: %w", err)
	}

	var opErr error
	if err := conn.Control(func(fd uintptr) {
		opErr = fn(int(fd))
	}); err != nil {
		return fmt.Errorf("accessing descriptor: %w", errors.Join(os.ErrClosed, err))
	}
	return opErr
}

// Open opens a serial port for exclusive use and sets it to raw 8N1 mode.
func Open(name string, mode Mode) (*Port, error) {
	if err := validateMode(mode); err != nil {
		return nil, err
	}

	// A nonblocking descriptor puts the file into the runtime poller. The
	// poller gives read deadlines and lets Close stop a blocked call.
	file, err := os.OpenFile(name, os.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("opening serial port: %w", err)
	}

	port := &Port{file: file}
	port.timeout.Store(int64(DefaultReadTimeout))
	if err := file.SetReadDeadline(time.Time{}); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("serial port does not support deadlines: %w", err)
	}
	if err := port.control(func(fd int) error {
		// TIOCEXCL cannot exclude callers that already have a descriptor.
		// Hold this lock until the file closes.
		if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
			return fmt.Errorf("locking serial port: %w", err)
		}
		return configure(fd, mode)
	}); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("configuring serial port: %w", err)
	}
	return port, nil
}

// rawTermios changes settings to raw 8N1 with no flow control. A read
// returns when one byte is available.
func rawTermios(settings *unix.Termios) {
	settings.Iflag = 0
	settings.Oflag = 0
	settings.Lflag = 0
	settings.Cflag = settings.Cflag&unix.HUPCL | unix.CS8 | unix.CREAD | unix.CLOCAL
	settings.Cc[unix.VMIN] = 1
	settings.Cc[unix.VTIME] = 0
}

func lockExclusive(fd int) error {
	if err := unix.IoctlSetInt(fd, unix.TIOCEXCL, 0); err != nil {
		return fmt.Errorf("locking serial port: %w", err)
	}
	return nil
}
