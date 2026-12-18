package serial

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// sysRoot is the sysfs mount point. Tests change it.
var sysRoot = "/sys"

// listPorts reads sysfs and does not open a port. Opening a port can change
// its line settings or block on close.
func listPorts() ([]PortInfo, error) {
	classDir := filepath.Join(sysRoot, "class", "tty")
	entries, err := os.ReadDir(classDir)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", classDir, err)
	}

	var ports []PortInfo
	for _, entry := range entries {
		ttyDir := filepath.Join(classDir, entry.Name())
		device, err := filepath.EvalSymlinks(filepath.Join(ttyDir, "device"))
		if errors.Is(err, fs.ErrNotExist) {
			continue // A virtual terminal has no device.
		}
		if err != nil {
			return nil, fmt.Errorf("resolving device of %s: %w", entry.Name(), err)
		}

		// The kernel makes a serial8250 entry for each possible UART. The
		// type of an entry without hardware is 0 (PORT_UNKNOWN).
		if readAttribute(ttyDir, "type") == "0" {
			continue
		}

		port := PortInfo{
			Name: "/dev/" + entry.Name(),
		}
		if usbDir := usbDevice(device); usbDir != "" {
			port.IsUSB = true
			port.Manufacturer = readAttribute(usbDir, "manufacturer")
			port.PID = strings.ToUpper(readAttribute(usbDir, "idProduct"))
			port.Product = readAttribute(usbDir, "product")
			port.SerialNumber = readAttribute(usbDir, "serial")
			port.VID = strings.ToUpper(readAttribute(usbDir, "idVendor"))
		}

		ports = append(ports, port)
	}

	return ports, nil
}

// usbDevice returns the USB device directory above a tty device, or an
// empty string. A USB device directory has an idVendor attribute; a USB
// interface directory does not.
func usbDevice(dir string) string {
	devices := filepath.Join(sysRoot, "devices")
	for strings.HasPrefix(dir, devices+string(filepath.Separator)) {
		if _, err := os.Stat(filepath.Join(dir, "idVendor")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}

	return ""
}

// readAttribute returns the first line of a sysfs attribute. A missing or
// unreadable attribute gives an empty string.
func readAttribute(dir, name string) string {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(data), "\n")

	return strings.TrimSpace(line)
}
