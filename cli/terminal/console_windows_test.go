package terminal

import (
	"io"
	"os"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
	"golang.org/x/sys/windows"
)

// openConsole opens the console of the process. It skips the test if there is no console.
func openConsole(t *testing.T, name string) *os.File {
	t.Helper()

	file, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no console: %v", err)
	}
	t.Cleanup(func() {
		_ = file.Close()
	})

	if !IsTerminal(file) {
		t.Skip("no console")
	}
	return file
}

// A console shows escape sequences as text until a program sets the mode for them.
func TestProgressEnablesConsoleEscapes(t *testing.T) {
	file := openConsole(t, "CONOUT$")
	console := windows.Handle(file.Fd())

	var original uint32
	assert.NoError(t, windows.GetConsoleMode(console, &original))
	t.Cleanup(func() {
		_ = windows.SetConsoleMode(console, original)
	})
	assert.NoError(t, windows.SetConsoleMode(console, original&^windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING))

	display := NewProgress(file)
	assert.True(t, display.terminal)

	var mode uint32
	assert.NoError(t, windows.GetConsoleMode(console, &mode))
	assert.True(t, mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0)
}

// Close waited until the user entered a line, because Windows cannot close a file during a read.
func TestReaderCloseStopsConsoleRead(t *testing.T) {
	reader := NewReader(openConsole(t, "CONIN$"))
	done := make(chan error, 1)

	// Give the goroutine time to block in the console read.
	time.Sleep(50 * time.Millisecond)
	go func() {
		if err := reader.Close(); err != nil {
			done <- err
			return
		}
		_, err := reader.Read(make([]byte, 1))
		done <- err
	}()

	assertStops(t, done, io.ErrClosedPipe)
}
