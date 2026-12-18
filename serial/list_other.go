//go:build !linux && !darwin && !windows

package serial

func listPorts() ([]PortInfo, error) { return nil, ErrUnsupported }
