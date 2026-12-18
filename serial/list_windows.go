package serial

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The bus-reported description is the iProduct string of the USB device.
// Windows reads it when it installs the device, thus no request goes to the
// device here.
var (
	keyBusReportedDescription = propertyKey("{540B947E-8B40-45BC-A8A2-6A0B894CBDA2}", 4)
	keyParent                 = propertyKey("{4340A6C5-93FA-4706-972C-7B648008A5A7}", 8)
)

func listPorts() ([]PortInfo, error) {
	guids, err := windows.SetupDiClassGuidsFromNameEx("Ports", "")
	if err != nil {
		return nil, fmt.Errorf("finding the Ports device class: %w", err)
	}

	var ports []PortInfo
	for i := range guids {
		classPorts, err := listClass(&guids[i])
		if err != nil {
			return nil, err
		}
		ports = append(ports, classPorts...)
	}

	return ports, nil
}

func listClass(guid *windows.GUID) ([]PortInfo, error) {
	set, err := windows.SetupDiGetClassDevsEx(guid, "", 0, windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		return nil, fmt.Errorf("listing serial devices: %w", err)
	}
	defer func() { _ = set.Close() }()

	var ports []PortInfo
	for index := 0; ; index++ {
		data, err := set.EnumDeviceInfo(index)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			return ports, nil
		}
		if err != nil {
			return nil, fmt.Errorf("reading serial device %d: %w", index, err)
		}

		name := portName(set, data)
		if !strings.HasPrefix(name, "COM") {
			continue // A parallel port (LPT) is also in the Ports class.
		}
		ports = append(ports, portInfo(set, data, name))
	}
}

func portName(set windows.DevInfo, data *windows.DevInfoData) string {
	key, err := set.OpenDevRegKey(data, windows.DICS_FLAG_GLOBAL, 0, windows.DIREG_DEV, windows.KEY_READ)
	if err != nil {
		return ""
	}
	defer func() { _ = windows.RegCloseKey(key) }()

	var buf [256]uint16
	size := uint32(len(buf) * 2)
	name, err := windows.UTF16PtrFromString("PortName")
	if err != nil {
		return ""
	}
	if err := windows.RegQueryValueEx(key, name, nil, nil, (*byte)(unsafe.Pointer(&buf[0])), &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

func portInfo(set windows.DevInfo, data *windows.DevInfoData, name string) PortInfo {
	port := PortInfo{
		Name: name,
	}
	instance, err := set.DeviceInstanceID(data)
	if err != nil {
		return port
	}
	parseInstanceID(instance, &port)
	if !port.IsUSB {
		return port
	}

	// A function of a composite device has the serial number in the
	// instance ID of its parent.
	if port.SerialNumber == "" {
		if parent, ok := stringProperty(set, data, &keyParent); ok {
			var parentPort PortInfo
			parseInstanceID(parent, &parentPort)
			if parentPort.VID == port.VID && parentPort.PID == port.PID {
				port.SerialNumber = parentPort.SerialNumber
			}
		}
	}

	if product, ok := stringProperty(set, data, &keyBusReportedDescription); ok {
		port.Product = product
	} else if value, err := set.DeviceRegistryProperty(data, windows.SPDRP_FRIENDLYNAME); err == nil {
		port.Product, _ = value.(string)
	}

	if value, err := set.DeviceRegistryProperty(data, windows.SPDRP_MFG); err == nil {
		port.Manufacturer, _ = value.(string)
	}

	return port
}

func stringProperty(set windows.DevInfo, data *windows.DevInfoData, key *windows.DEVPROPKEY) (string, bool) {
	value, err := windows.SetupDiGetDeviceProperty(set, data, key)
	if err != nil {
		return "", false
	}
	text, ok := value.(string)

	return text, ok && text != ""
}

func propertyKey(guid string, id windows.DEVPROPID) windows.DEVPROPKEY {
	fmtID, err := windows.GUIDFromString(guid)
	if err != nil {
		panic(err)
	}
	return windows.DEVPROPKEY{
		FmtID: windows.DEVPROPGUID(fmtID),
		PID:   id,
	}
}
