// Package serial opens serial ports and lists them on Linux, macOS, and
// Windows. It does not use cgo. On macOS, the port list calls IOKit through
// purego.
//
// The package supports raw 8N1 transfers: eight data bits, no parity, one
// stop bit, and no flow control. It is not a general serial library.
//
// The design follows go.bug.st/serial by Cristian Maglie, which uses the BSD
// 3-clause license. LICENSE.go-serial in this directory holds its notice. This
// package also corrects these known problems of that library:
//
//   - A read timeout returns ErrTimeout, which satisfies os.IsTimeout, and
//     not zero bytes with a nil error.
//   - Write sends all the data or returns an error, as io.Writer requires.
//   - Close stops a blocked Read or Write on all systems. On Windows, Close
//     cancels pending I/O without a data race on the handle.
//   - Unix ports use the Go runtime poller and not select, so a file
//     descriptor above 1024 works.
//   - A call after Close returns os.ErrClosed and does not touch a reused
//     file descriptor.
//   - The port list does not open a port, thus it does not change the
//     settings of a port that another program uses.
//   - On macOS, Open sets a non-standard speed after a standard one, thus a
//     non-standard speed that the system kept does not cause EINVAL.
//   - On Windows, a USB instance ID that Windows made is not a serial number,
//     and the product name comes from the USB device when Windows has it.
package serial
