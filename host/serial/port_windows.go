package serial

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// queueSize is the driver buffer size that Open requests for each direction.
// A large receive queue keeps data while no Read is pending.
const queueSize = 64 << 10

// Port is an open serial port. Read, Write, and Close can run at the same
// time in different goroutines. Close stops a blocked Read or Write.
type Port struct {
	// mu guards closed and the start of each operation. No lock is held
	// while the driver runs an operation.
	closed  bool
	mu      sync.Mutex
	pending sync.WaitGroup
	// timeout is the read timeout. mu guards it.
	timeout time.Duration

	handle windows.Handle
}

// Close cancels the pending operations and closes the port. A second call
// returns nil.
func (p *Port) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.mu.Unlock()

	// An operation can start after a cancel request and before it is
	// queued. Cancel again until all operations stop.
	done := make(chan struct{})
	go func() {
		p.pending.Wait()
		close(done)
	}()

	var cancelErr error
	for stopped := false; !stopped; {
		if err := windows.CancelIoEx(p.handle, nil); err != nil && !errors.Is(err, windows.ERROR_NOT_FOUND) {
			cancelErr = err
		}

		select {
		case <-done:
			stopped = true
		case <-time.After(time.Millisecond):
		}
	}

	if err := errors.Join(cancelErr, windows.CloseHandle(p.handle)); err != nil {
		return fmt.Errorf("closing serial port: %w", err)
	}
	return nil
}

// Read reads the available data, at least one byte. It returns ErrTimeout
// when no data arrives in the read timeout. An empty buf returns at once.
func (p *Port) Read(buf []byte) (int, error) {
	if len(buf) == 0 {
		return 0, p.checkOpen()
	}

	p.mu.Lock()
	timeout := p.timeout
	p.mu.Unlock()

	return readUntil(time.Now().Add(timeout), func() (int, error) {
		return p.transfer(buf, windows.ReadFile)
	})
}

// ResetInputBuffer discards the received data that was not read.
func (p *Port) ResetInputBuffer() error {
	if err := p.begin(); err != nil {
		return err
	}
	defer p.pending.Done()

	if err := windows.PurgeComm(p.handle, windows.PURGE_RXCLEAR); err != nil {
		return fmt.Errorf("clearing serial input: %w", err)
	}
	return nil
}

// SetReadTimeout sets the longest time that Read waits for the first byte.
// Read returns when the line is idle for one millisecond after a byte.
func (p *Port) SetReadTimeout(timeout time.Duration) error {
	if err := validateTimeout(timeout); err != nil {
		return err
	}
	ms := max(timeout.Milliseconds(), 1)
	if ms >= math.MaxUint32 {
		return fmt.Errorf("invalid read timeout %s", timeout)
	}

	if err := p.begin(); err != nil {
		return err
	}
	defer p.pending.Done()

	// A MAXDWORD interval with a MAXDWORD multiplier can leave an idle read
	// pending on some drivers and under Wine. A one millisecond interval
	// ends a short reply.
	settings := windows.CommTimeouts{
		ReadIntervalTimeout:      1,
		ReadTotalTimeoutConstant: uint32(ms),
	}
	if err := windows.SetCommTimeouts(p.handle, &settings); err != nil {
		return fmt.Errorf("setting serial timeout: %w", err)
	}
	p.mu.Lock()
	p.timeout = time.Duration(ms) * time.Millisecond
	p.mu.Unlock()

	return nil
}

// Write writes all of buf. It returns an error if it cannot write all bytes.
func (p *Port) Write(buf []byte) (int, error) {
	if len(buf) == 0 {
		return 0, p.checkOpen()
	}

	written := 0
	for written < len(buf) {
		n, err := p.transfer(buf[written:], windows.WriteFile)
		written += n
		if err != nil {
			return written, err
		}
		if n == 0 {
			return written, fmt.Errorf("writing serial port: %w", io.ErrShortWrite)
		}
	}

	return written, nil
}

// begin registers an operation. The caller calls p.pending.Done when the
// operation ends. Close keeps the handle until then.
func (p *Port) begin() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return os.ErrClosed
	}
	p.pending.Add(1)

	return nil
}

func (p *Port) checkOpen() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return os.ErrClosed
	}
	return nil
}

func (p *Port) transfer(buf []byte, submit transferFunc) (int, error) {
	if err := p.begin(); err != nil {
		return 0, err
	}
	defer p.pending.Done()

	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, fmt.Errorf("creating serial event: %w", err)
	}
	defer func() { _ = windows.CloseHandle(event) }()

	var count uint32
	op := &windows.Overlapped{
		HEvent: event,
	}
	err = submit(p.handle, buf, &count, op)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		err = windows.GetOverlappedResult(p.handle, op, &count, true)
	}

	runtime.KeepAlive(buf)

	if errors.Is(err, windows.ERROR_OPERATION_ABORTED) {
		return int(count), fmt.Errorf("serial transfer: %w", errors.Join(os.ErrClosed, err))
	}
	if err != nil {
		return int(count), fmt.Errorf("serial transfer: %w", err)
	}
	return int(count), nil
}

// Open opens a serial port for exclusive use and sets it to raw 8N1 mode.
func Open(name string, mode Mode) (*Port, error) {
	if err := validateMode(mode); err != nil {
		return nil, err
	}

	const prefix = `\\.\`
	path, err := windows.UTF16PtrFromString(prefix + strings.TrimPrefix(name, prefix))
	if err != nil {
		return nil, fmt.Errorf("serial port name: %w", err)
	}
	handle, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, fmt.Errorf("opening serial port: %w", err)
	}

	port := &Port{handle: handle}
	if err := configure(handle, mode); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}
	if err := port.SetReadTimeout(DefaultReadTimeout); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}
	return port, nil
}

type transferFunc func(windows.Handle, []byte, *uint32, *windows.Overlapped) error

func configure(handle windows.Handle, mode Mode) error {
	if uint64(mode.BaudRate) > math.MaxUint32 {
		return fmt.Errorf("invalid baud rate %d", mode.BaudRate)
	}

	// The queue size is a request. A driver can use another size.
	_ = windows.SetupComm(handle, queueSize, queueSize)

	var settings windows.DCB
	settings.DCBlength = uint32(unsafe.Sizeof(settings))
	if err := windows.GetCommState(handle, &settings); err != nil {
		return fmt.Errorf("getting terminal mode: %w", err)
	}

	const binaryMode = 1
	settings.Flags = binaryMode | windows.DTR_CONTROL_ENABLE | windows.RTS_CONTROL_ENABLE
	settings.BaudRate = uint32(mode.BaudRate)
	settings.ByteSize = 8
	settings.Parity = windows.NOPARITY
	settings.StopBits = windows.ONESTOPBIT
	if err := windows.SetCommState(handle, &settings); err != nil {
		return fmt.Errorf("setting terminal mode: %w", err)
	}
	return nil
}

// readUntil repeats an empty read until the deadline passes. The usbser
// driver can end a read with no data about one timer tick after it starts,
// long before the total timeout, because it applies the read interval
// timeout before the first byte. A reply that arrives after such a read
// would otherwise be taken as the reply to the next request.
func readUntil(deadline time.Time, read func() (int, error)) (int, error) {
	for {
		n, err := read()
		if err != nil && !errors.Is(err, windows.ERROR_TIMEOUT) {
			return n, err
		}
		if n > 0 {
			return n, nil
		}
		if !time.Now().Before(deadline) {
			return 0, ErrTimeout
		}
	}
}
