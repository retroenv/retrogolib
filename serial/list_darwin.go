package serial

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"github.com/retroenv/retrogolib/internal/dynlib"
)

const (
	cfNumberSInt32Type   = 3
	cfStringEncodingUTF8 = 0x08000100

	// IORegistryEntrySearchCFProperty options: search the parents too.
	registryIterateRecursively = 1
	registryIterateParents     = 2

	// iteratorRetries limits the restarts when the registry changes during
	// the iteration, for example when a device connects.
	iteratorRetries = 5
)

// ioKit holds the IOKit and CoreFoundation functions. purego calls them, thus
// the package needs no cgo. Object handles are mach ports (uint32); Core
// Foundation references are pointers.
type ioKit struct {
	IOIteratorIsValid               func(iterator uint32) bool
	IOIteratorNext                  func(iterator uint32) uint32
	IOIteratorReset                 func(iterator uint32)
	IOObjectRelease                 func(object uint32) int32
	IORegistryEntryCreateCFProperty func(entry uint32, key uintptr, allocator uintptr, options uint32) uintptr
	IORegistryEntrySearchCFProperty func(entry uint32, plane string, key uintptr, allocator uintptr, options uint32) uintptr
	IOServiceGetMatchingServices    func(mainPort uint32, matching uintptr, iterator *uint32) int32
	IOServiceMatching               func(name string) uintptr

	CFGetTypeID                       func(ref uintptr) uintptr
	CFNumberGetTypeID                 func() uintptr
	CFNumberGetValue                  func(number uintptr, numberType int, value unsafe.Pointer) bool
	CFRelease                         func(ref uintptr)
	CFStringCreateWithCString         func(allocator uintptr, text string, encoding uint32) uintptr
	CFStringGetCString                func(str uintptr, buf *byte, size int, encoding uint32) bool
	CFStringGetLength                 func(str uintptr) int
	CFStringGetMaximumSizeForEncoding func(length int, encoding uint32) int
	CFStringGetTypeID                 func() uintptr
}

var loadIOKit = sync.OnceValues(func() (*ioKit, error) {
	kit := &ioKit{}
	ioKitFunctions := map[string]any{
		"IOIteratorIsValid":               &kit.IOIteratorIsValid,
		"IOIteratorNext":                  &kit.IOIteratorNext,
		"IOIteratorReset":                 &kit.IOIteratorReset,
		"IOObjectRelease":                 &kit.IOObjectRelease,
		"IORegistryEntryCreateCFProperty": &kit.IORegistryEntryCreateCFProperty,
		"IORegistryEntrySearchCFProperty": &kit.IORegistryEntrySearchCFProperty,
		"IOServiceGetMatchingServices":    &kit.IOServiceGetMatchingServices,
		"IOServiceMatching":               &kit.IOServiceMatching,
	}
	if _, err := dynlib.LoadFunctions("/System/Library/Frameworks/IOKit.framework/IOKit", ioKitFunctions); err != nil {
		return nil, fmt.Errorf("loading IOKit: %w", err)
	}

	cfFunctions := map[string]any{
		"CFGetTypeID":                       &kit.CFGetTypeID,
		"CFNumberGetTypeID":                 &kit.CFNumberGetTypeID,
		"CFNumberGetValue":                  &kit.CFNumberGetValue,
		"CFRelease":                         &kit.CFRelease,
		"CFStringCreateWithCString":         &kit.CFStringCreateWithCString,
		"CFStringGetCString":                &kit.CFStringGetCString,
		"CFStringGetLength":                 &kit.CFStringGetLength,
		"CFStringGetMaximumSizeForEncoding": &kit.CFStringGetMaximumSizeForEncoding,
		"CFStringGetTypeID":                 &kit.CFStringGetTypeID,
	}
	if _, err := dynlib.LoadFunctions("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", cfFunctions); err != nil {
		return nil, fmt.Errorf("loading CoreFoundation: %w", err)
	}
	return kit, nil
})

// serialServices returns the IOSerialBSDClient objects. The caller
// releases each object.
func (k *ioKit) serialServices() ([]uint32, error) {
	// The call consumes the reference to the matching dictionary.
	matching := k.IOServiceMatching("IOSerialBSDClient")
	if matching == 0 {
		return nil, errors.New("creating the IOKit serial matching dictionary")
	}
	var iterator uint32
	if result := k.IOServiceGetMatchingServices(0, matching, &iterator); result != 0 {
		return nil, fmt.Errorf("IOServiceGetMatchingServices failed with code %#x", uint32(result))
	}
	defer k.IOObjectRelease(iterator)

	for range iteratorRetries {
		var services []uint32
		for service := k.IOIteratorNext(iterator); service != 0; service = k.IOIteratorNext(iterator) {
			services = append(services, service)
		}

		if k.IOIteratorIsValid(iterator) {
			return services, nil
		}

		for _, service := range services {
			k.IOObjectRelease(service)
		}

		k.IOIteratorReset(iterator)
	}

	return nil, errors.New("the IOKit registry changed during the serial port search")
}

func (k *ioKit) portInfo(service uint32) PortInfo {
	// The callout device (cu.*) does not wait for carrier detect.
	port := PortInfo{
		Name: k.stringProperty(k.IORegistryEntryCreateCFProperty(service, k.cfString("IOCalloutDevice"), 0, 0)),
	}

	vid, okVID := k.parentNumber(service, "idVendor")
	pid, okPID := k.parentNumber(service, "idProduct")
	if !okVID || !okPID {
		return port
	}
	port.IsUSB = true
	port.Manufacturer = k.parentString(service, "USB Vendor Name", "kUSBVendorString")
	port.PID = hex4(pid)
	port.Product = k.parentString(service, "USB Product Name", "kUSBProductString")
	port.SerialNumber = k.parentString(service, "USB Serial Number", "kUSBSerialNumberString")
	port.VID = hex4(vid)

	return port
}

// parentString returns the first key that the nearest parent has.
func (k *ioKit) parentString(service uint32, keys ...string) string {
	for _, key := range keys {
		if text := k.stringProperty(k.search(service, key)); text != "" {
			return text
		}
	}

	return ""
}

func (k *ioKit) parentNumber(service uint32, key string) (int32, bool) {
	ref := k.search(service, key)
	if ref == 0 {
		return 0, false
	}
	defer k.CFRelease(ref)

	if k.CFGetTypeID(ref) != k.CFNumberGetTypeID() {
		return 0, false
	}
	var value int32
	ok := k.CFNumberGetValue(ref, cfNumberSInt32Type, unsafe.Pointer(&value))

	return value, ok
}

// search returns a new reference to the property of the nearest object that
// has it, starting at service, or 0.
func (k *ioKit) search(service uint32, key string) uintptr {
	return k.IORegistryEntrySearchCFProperty(service, "IOService", k.cfString(key), 0,
		registryIterateRecursively|registryIterateParents)
}

// cfString returns a Core Foundation string. It caches each key, because
// the package uses few keys and keeps them for the process lifetime.
func (k *ioKit) cfString(text string) uintptr {
	cfStrings.Lock()
	defer cfStrings.Unlock()
	if ref, ok := cfStrings.refs[text]; ok {
		return ref
	}
	ref := k.CFStringCreateWithCString(0, text, cfStringEncodingUTF8)
	cfStrings.refs[text] = ref

	return ref
}

// stringProperty converts and releases a property reference. A missing
// or non-string property gives an empty string.
func (k *ioKit) stringProperty(ref uintptr) string {
	if ref == 0 {
		return ""
	}
	defer k.CFRelease(ref)

	if k.CFGetTypeID(ref) != k.CFStringGetTypeID() {
		return ""
	}
	size := k.CFStringGetMaximumSizeForEncoding(k.CFStringGetLength(ref), cfStringEncodingUTF8) + 1
	if size <= 1 {
		return ""
	}
	buf := make([]byte, size)
	if !k.CFStringGetCString(ref, &buf[0], size, cfStringEncodingUTF8) {
		return ""
	}
	text, _, _ := strings.Cut(string(buf), "\x00")

	return text
}

// listPorts reads the IOKit registry and does not open a port.
func listPorts() ([]PortInfo, error) {
	kit, err := loadIOKit()
	if err != nil {
		return nil, err
	}
	services, err := kit.serialServices()
	if err != nil {
		return nil, err
	}

	ports := make([]PortInfo, 0, len(services))
	for _, service := range services {
		port := kit.portInfo(service)
		kit.IOObjectRelease(service)
		if port.Name != "" {
			ports = append(ports, port)
		}
	}

	return ports, nil
}

var cfStrings = struct {
	sync.Mutex
	refs map[string]uintptr
}{refs: map[string]uintptr{}}

func hex4(value int32) string {
	return fmt.Sprintf("%04X", uint16(value))
}
