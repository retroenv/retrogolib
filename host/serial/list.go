package serial

import (
	"cmp"
	"slices"
)

// ListPorts returns the serial ports of the host, sorted by name. It does
// not open a port.
func ListPorts() ([]PortInfo, error) {
	ports, err := listPorts()
	if err != nil {
		return nil, err
	}
	slices.SortFunc(ports, func(a, b PortInfo) int {
		return cmp.Compare(a.Name, b.Name)
	})

	return ports, nil
}
