package terminal

import (
	"io"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// supportsEscapes reports if the stream is a terminal that accepts escape sequences. A Windows
// console accepts them only in a special mode, which this function sets.
func supportsEscapes(stream io.Writer) bool {
	file, ok := stream.(*os.File)
	if !ok {
		return false
	}

	var mode uint32
	console := windows.Handle(file.Fd())
	if err := windows.GetConsoleMode(console, &mode); err != nil {
		return false
	}
	return windows.SetConsoleMode(console, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}

// stopConsoleRead stops a blocked read of a console and waits until done closes. Without this, a
// close of the file waits for the next input line.
func stopConsoleRead(source io.Reader, done <-chan struct{}) {
	file, ok := source.(*os.File)
	if !ok || !IsTerminal(file) {
		return
	}

	console := windows.Handle(file.Fd())
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	// Repeat the call, because the read can start just after it.
	for {
		_ = windows.CancelIoEx(console, nil)
		select {
		case <-done:
			return
		case <-ticker.C:
		}
	}
}
