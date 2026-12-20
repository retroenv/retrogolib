package serial

import "strings"

// parseInstanceID sets the USB fields from a Windows device instance ID:
//
//	USB\VID_2341&PID_0043\85736323838351F0E1A1
//	FTDIBUS\VID_0403+PID_6001+A50285BIA\0000
//
// Windows makes an instance ID such as 8&24E5CFC7&0&3 when the device has no
// serial number. That ID contains "&" and is not a serial number.
func parseInstanceID(id string, port *PortInfo) {
	bus, rest, ok := strings.Cut(strings.ToUpper(id), `\`)
	if !ok {
		return
	}

	var hardware, serial string
	switch bus {
	case "USB":
		hardware, serial, _ = strings.Cut(rest, `\`)
		if strings.Contains(serial, "&") {
			serial = ""
		}

	case "FTDIBUS":
		hardware, _, _ = strings.Cut(rest, `\`)
		parts := strings.SplitN(hardware, "+", 3)
		if len(parts) == 3 {
			serial = parts[2]
		}

	default:
		return
	}

	vid := field(hardware, "VID_")
	pid := field(hardware, "PID_")
	if vid == "" || pid == "" {
		return
	}
	port.IsUSB = true
	port.PID = pid
	port.SerialNumber = serial
	port.VID = vid
}

// field returns the 4 hex digits after prefix, or an empty string.
func field(text, prefix string) string {
	_, value, ok := strings.Cut(text, prefix)
	if !ok || len(value) < 4 {
		return ""
	}
	value = value[:4]
	for _, c := range value {
		if !strings.ContainsRune("0123456789ABCDEF", c) {
			return ""
		}
	}

	return value
}
