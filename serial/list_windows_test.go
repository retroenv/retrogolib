package serial

import (
	"strings"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

// ListPorts must work on any Windows host, also without serial devices.
// Every port is a COM port. A USB port has a hexadecimal vendor and
// product ID.
func TestListPortsWindows(t *testing.T) {
	ports, err := ListPorts()
	assert.NoError(t, err)
	for _, port := range ports {
		t.Logf("%s usb=%t %s:%s %q", port.Name, port.IsUSB, port.VID, port.PID, port.Product)
		assert.True(t, strings.HasPrefix(port.Name, "COM"))
		if port.IsUSB {
			assert.Len(t, port.VID, 4)
			assert.Len(t, port.PID, 4)
		}
	}
}
