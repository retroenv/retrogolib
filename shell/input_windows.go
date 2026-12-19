package shell

import (
	"context"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// Cancel a pending console read. Repeat if cancellation occurs just before Read starts.
func newTerminalInput(ctx context.Context, file *os.File) (terminalReader, func(), error) {
	handle := windows.Handle(file.Fd())
	done := make(chan struct{})
	stopped := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(stopped)
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()

		for {
			_ = windows.CancelIoEx(handle, nil)
			select {
			case <-done:
				return
			case <-ticker.C:
			}
		}
	})
	cleanup := func() {
		if !stop() {
			close(done)
			<-stopped
		}
	}
	read := func(data []byte) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, fmt.Errorf("waiting for terminal input: %w", err)
		}
		return file.Read(data)
	}

	return read, cleanup, nil
}
