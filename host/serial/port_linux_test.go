package serial

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
	"golang.org/x/sys/unix"
)

func TestPortBinaryDataAndTimeout(t *testing.T) {
	master, port := terminalPair(t)
	assert.NoError(t, port.ResetInputBuffer())

	data := []byte{0, '\r', '\n', 0x11, 0x13, 0xff}
	_, err := master.Write(data)
	assert.NoError(t, err)
	buf := make([]byte, len(data))
	for done := 0; done < len(buf); {
		n, err := port.Read(buf[done:])
		assert.NoError(t, err)
		done += n
	}
	assert.Equal(t, data, buf)

	assert.NoError(t, port.SetReadTimeout(10*time.Millisecond))
	n, err := port.Read(buf)
	assert.Equal(t, 0, n)
	assert.ErrorIs(t, err, ErrTimeout)

	n, err = port.Read(nil)
	assert.Equal(t, 0, n)
	assert.NoError(t, err)
}

// Close must stop a Read or Write that waits. go.bug.st/serial did not stop
// a blocked Write.
func TestCloseStopsBlockedIO(t *testing.T) {
	for _, direction := range []string{"read", "write"} {
		t.Run(direction, func(t *testing.T) {
			_, port := terminalPair(t)
			assert.NoError(t, port.SetReadTimeout(time.Minute))
			done := make(chan error, 1)
			go func() {
				var err error
				if direction == "write" {
					_, err = port.Write(make([]byte, 1<<20))
				} else {
					_, err = port.Read(make([]byte, 1))
				}
				done <- err
			}()

			select {
			case err := <-done:
				t.Fatalf("operation ended before close: %v", err)
			case <-time.After(30 * time.Millisecond):
			}

			assert.NoError(t, port.Close())
			select {
			case err := <-done:
				assert.ErrorIs(t, err, os.ErrClosed)
			case <-time.After(time.Second):
				t.Fatal("I/O blocked after close")
			}

			assert.NoError(t, port.Close())
			_, err := port.Write([]byte{1})
			assert.ErrorIs(t, err, os.ErrClosed)
			assert.ErrorIs(t, port.ResetInputBuffer(), os.ErrClosed)
			assert.ErrorIs(t, port.SetReadTimeout(time.Second), os.ErrClosed)
		})
	}
}

func TestOpenIsExclusive(t *testing.T) {
	_, port := terminalPair(t)
	name := port.file.Name()
	_, err := Open(name, Mode{BaudRate: 921600})
	assert.Error(t, err)

	assert.NoError(t, port.Close())
	again, err := Open(name, Mode{BaudRate: 921600})
	assert.NoError(t, err)
	assert.NoError(t, again.Close())
}

func TestOpenRejectsMode(t *testing.T) {
	_, err := Open("/dev/null", Mode{})
	assert.Error(t, err)
	_, port := terminalPair(t)
	_, err = Open(port.file.Name(), Mode{BaudRate: 12345})
	assert.Error(t, err)
}

func TestListPortsFromSysfs(t *testing.T) {
	root := t.TempDir()
	usb := filepath.Join(root, "devices", "pci0000:00", "usb1", "1-2")
	acm := filepath.Join(usb, "1-2:1.0", "tty", "ttyACM0")
	uart := filepath.Join(root, "devices", "platform", "serial8250", "serial8250:0.0")
	writeFiles(t, map[string]string{
		filepath.Join(usb, "idVendor"):     "1209\n",
		filepath.Join(usb, "idProduct"):    "2201\n",
		filepath.Join(usb, "manufacturer"): "Krikzz\n",
		filepath.Join(usb, "product"):      "EverDrive N8\n",
		filepath.Join(usb, "serial"):       "\n",
		filepath.Join(acm, "dev"):          "166:0\n",
		filepath.Join(uart, "dev"):         "4:64\n",
	})

	class := filepath.Join(root, "class", "tty")
	makeTTY(t, class, "ttyACM0", filepath.Join(usb, "1-2:1.0"), "")
	makeTTY(t, class, "ttyS0", uart, "0")
	makeTTY(t, class, "ttyS1", uart, "4")
	makeTTY(t, class, "tty0", "", "")

	sysRoot = root
	t.Cleanup(func() {
		sysRoot = "/sys"
	})

	ports, err := ListPorts()
	assert.NoError(t, err)
	assert.Equal(t, []PortInfo{
		{
			Name:         "/dev/ttyACM0",
			IsUSB:        true,
			Manufacturer: "Krikzz",
			PID:          "2201",
			Product:      "EverDrive N8",
			VID:          "1209",
		},
		{
			Name: "/dev/ttyS1",
		},
	}, ports)
}

func makeTTY(t *testing.T, class, name, device, uartType string) {
	t.Helper()
	dir := filepath.Join(class, name)
	assert.NoError(t, os.MkdirAll(dir, 0o755))
	if device != "" {
		assert.NoError(t, os.Symlink(device, filepath.Join(dir, "device")))
	}
	if uartType != "" {
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "type"), []byte(uartType+"\n"), 0o644))
	}
}

func writeFiles(t *testing.T, files map[string]string) {
	t.Helper()
	for name, content := range files {
		assert.NoError(t, os.MkdirAll(filepath.Dir(name), 0o755))
		assert.NoError(t, os.WriteFile(name, []byte(content), 0o644))
	}
}

func terminalPair(t *testing.T) (*os.File, *Port) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	assert.NoError(t, err)
	master := os.NewFile(uintptr(fd), "/dev/ptmx")
	t.Cleanup(func() {
		_ = master.Close()
	})

	assert.NoError(t, unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0))
	number, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	assert.NoError(t, err)
	port, err := Open(fmt.Sprintf("/dev/pts/%d", number), Mode{BaudRate: 921600})
	assert.NoError(t, err)
	t.Cleanup(func() {
		_ = port.Close()
	})
	return master, port
}

// Two callers could open the same terminal before either set TIOCEXCL.
func TestConcurrentOpen(t *testing.T) {
	_, port := terminalPair(t)
	name := port.file.Name()
	assert.NoError(t, port.Close())

	for range 32 {
		start := make(chan struct{})
		results := make(chan *Port, 2)
		for range 2 {
			go func() {
				<-start
				p, _ := Open(name, Mode{BaudRate: 9600})
				results <- p
			}()
		}
		close(start)
		a := <-results
		b := <-results
		if a != nil {
			assert.NoError(t, a.Close())
		}
		if b != nil {
			assert.NoError(t, b.Close())
		}
		assert.True(t, (a == nil) != (b == nil))
	}
}

// A failed open must not change the settings of the lock owner.
func TestLockedTerminalKeepsSettings(t *testing.T) {
	_, port := terminalPair(t)
	name := port.file.Name()
	assert.NoError(t, port.Close())
	fd, err := unix.Open(name, unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	assert.NoError(t, err)
	defer func() { _ = unix.Close(fd) }()
	assert.NoError(t, unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB))
	before, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	assert.NoError(t, err)
	other, err := Open(name, Mode{BaudRate: 9600})
	if other != nil {
		_ = other.Close()
	}
	assert.ErrorIs(t, err, unix.EWOULDBLOCK)
	after, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	assert.NoError(t, err)
	assert.Equal(t, *before, *after)
}

// Concurrent reads used one deadline. Each read must get a full timeout.
func TestConcurrentReadTimeouts(t *testing.T) {
	_, port := terminalPair(t)
	const timeout = 40 * time.Millisecond
	assert.NoError(t, port.SetReadTimeout(timeout))
	done := make(chan error, 2)
	start := time.Now()
	for range 2 {
		go func() {
			_, err := port.Read(make([]byte, 1))
			done <- err
		}()
	}
	for range 2 {
		assert.ErrorIs(t, <-done, ErrTimeout)
	}
	assert.True(t, time.Since(start) >= 2*timeout)
}
