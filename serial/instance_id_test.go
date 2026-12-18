package serial

import (
	"os"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestParseInstanceID(t *testing.T) {
	tests := []struct {
		id   string
		want PortInfo
	}{
		{
			id: `USB\VID_2341&PID_0043\85736323838351F0E1A1`,
			want: PortInfo{
				IsUSB:        true,
				PID:          "0043",
				SerialNumber: "85736323838351F0E1A1",
				VID:          "2341",
			},
		},
		{
			// Windows made this ID because the device has no serial number.
			id: `USB\VID_0403&PID_6001\8&24E5CFC7&0&3`,
			want: PortInfo{
				IsUSB: true,
				PID:   "6001",
				VID:   "0403",
			},
		},
		{
			id: `FTDIBUS\VID_0403+PID_6001+A50285BIA\0000`,
			want: PortInfo{
				IsUSB:        true,
				PID:          "6001",
				SerialNumber: "A50285BIA",
				VID:          "0403",
			},
		},
		{
			id: `USB\VID_1209&PID_2201&MI_00\7&1C2B3D4E&0&0000`,
			want: PortInfo{
				IsUSB: true,
				PID:   "2201",
				VID:   "1209",
			},
		},
		{id: `ACPI\PNP0501\0`},
		{id: `USB\VID_XYZ&PID_0001\1`},
		{id: `USB`},
	}
	for _, test := range tests {
		var port PortInfo
		parseInstanceID(test.id, &port)
		assert.Equal(t, test.want, port, test.id)
	}
}

// A read timeout returned zero bytes and a nil error in go.bug.st/serial.
// ErrTimeout now works with os.IsTimeout and os.ErrDeadlineExceeded.
func TestTimeoutError(t *testing.T) {
	assert.True(t, os.IsTimeout(ErrTimeout))
	assert.ErrorIs(t, ErrTimeout, os.ErrDeadlineExceeded)
}
