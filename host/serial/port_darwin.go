package serial

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// ioctlSetSpeed is IOSSIOSPEED from IOKit/serial/ioss.h. It sets any speed
// that the driver supports.
const ioctlSetSpeed = 0x80045402

var baudRates = map[int]uint64{
	9600:   unix.B9600,
	19200:  unix.B19200,
	38400:  unix.B38400,
	57600:  unix.B57600,
	115200: unix.B115200,
	230400: unix.B230400,
}

// configure always writes a standard speed with TIOCSETA. The system can
// return a non-standard speed from TIOCGETA, and TIOCSETA refuses it with
// EINVAL. A non-standard speed is set after that with IOSSIOSPEED.
func configure(fd int, mode Mode) error {
	settings, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return fmt.Errorf("getting terminal mode: %w", err)
	}
	rawTermios(settings)

	speed, standard := baudRates[mode.BaudRate]
	if !standard {
		speed = unix.B9600
	}

	settings.Ispeed = speed
	settings.Ospeed = speed
	if err := unix.IoctlSetTermios(fd, unix.TIOCSETA, settings); err != nil {
		return fmt.Errorf("setting terminal mode: %w", err)
	}

	if !standard {
		if err := unix.IoctlSetPointerInt(fd, ioctlSetSpeed, mode.BaudRate); err != nil {
			return fmt.Errorf("setting baud rate %d: %w", mode.BaudRate, err)
		}
	}

	return lockExclusive(fd)
}

func flushInput(fd int) error {
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, unix.TCIFLUSH); err != nil {
		return fmt.Errorf("clearing serial input: %w", err)
	}
	return nil
}
