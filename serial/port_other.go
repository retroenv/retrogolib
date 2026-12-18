//go:build !linux && !darwin && !windows

package serial

import "time"

// Port is an open serial port. This system has no serial support.
type Port struct{}

// Close returns ErrUnsupported.
func (*Port) Close() error { return ErrUnsupported }

// Read returns ErrUnsupported.
func (*Port) Read([]byte) (int, error) { return 0, ErrUnsupported }

// ResetInputBuffer returns ErrUnsupported.
func (*Port) ResetInputBuffer() error { return ErrUnsupported }

// SetReadTimeout returns ErrUnsupported.
func (*Port) SetReadTimeout(time.Duration) error { return ErrUnsupported }

// Write returns ErrUnsupported.
func (*Port) Write([]byte) (int, error) { return 0, ErrUnsupported }

// Open returns ErrUnsupported.
func Open(string, Mode) (*Port, error) { return nil, ErrUnsupported }
