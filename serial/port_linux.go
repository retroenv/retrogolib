package serial

import (
	"fmt"

	"golang.org/x/sys/unix"
)

var baudRates = map[int]uint32{
	9600:    unix.B9600,
	19200:   unix.B19200,
	38400:   unix.B38400,
	57600:   unix.B57600,
	115200:  unix.B115200,
	230400:  unix.B230400,
	460800:  unix.B460800,
	500000:  unix.B500000,
	576000:  unix.B576000,
	921600:  unix.B921600,
	1000000: unix.B1000000,
	1152000: unix.B1152000,
	1500000: unix.B1500000,
	2000000: unix.B2000000,
	2500000: unix.B2500000,
	3000000: unix.B3000000,
	3500000: unix.B3500000,
	4000000: unix.B4000000,
}

func configure(fd int, mode Mode) error {
	speed, ok := baudRates[mode.BaudRate]
	if !ok {
		return fmt.Errorf("unsupported baud rate %d", mode.BaudRate)
	}

	settings, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return fmt.Errorf("getting terminal mode: %w", err)
	}
	rawTermios(settings)
	settings.Cflag |= speed
	settings.Ispeed = speed
	settings.Ospeed = speed
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, settings); err != nil {
		return fmt.Errorf("setting terminal mode: %w", err)
	}
	return lockExclusive(fd)
}

func flushInput(fd int) error {
	if err := unix.IoctlSetInt(fd, unix.TCFLSH, unix.TCIFLUSH); err != nil {
		return fmt.Errorf("clearing serial input: %w", err)
	}
	return nil
}
