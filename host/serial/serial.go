package serial

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// ErrTimeout is returned by Read when no data arrives before the read
// timeout. It satisfies os.IsTimeout and errors.Is(err, os.ErrDeadlineExceeded).
var ErrTimeout error = timeoutError{}

// ErrUnsupported is returned on an operating system without serial support.
var ErrUnsupported = errors.New("serial ports are not supported on this system")

// DefaultReadTimeout is the read timeout of a port that Open returns.
const DefaultReadTimeout = time.Second

// Mode is the line setting of a port. The data format is always 8N1.
type Mode struct {
	BaudRate int
}

// PortInfo describes one serial port of the host.
type PortInfo struct {
	// Name is the path or name to give to Open, for example /dev/ttyACM0,
	// /dev/cu.usbmodem1 or COM3.
	Name string

	// IsUSB is true for a USB serial port. The other fields are only set for
	// a USB port.
	IsUSB bool

	Manufacturer string
	PID          string // USB product ID as 4 upper-case hex digits.
	Product      string
	SerialNumber string
	VID          string // USB vendor ID as 4 upper-case hex digits.
}

type timeoutError struct{}

func (timeoutError) Error() string { return "serial read timeout" }

func (timeoutError) Timeout() bool { return true }

func (timeoutError) Is(target error) bool { return target == os.ErrDeadlineExceeded }

func validateMode(mode Mode) error {
	if mode.BaudRate <= 0 {
		return fmt.Errorf("invalid baud rate %d", mode.BaudRate)
	}
	return nil
}

func validateTimeout(timeout time.Duration) error {
	if timeout <= 0 {
		return fmt.Errorf("invalid read timeout %s", timeout)
	}
	return nil
}
