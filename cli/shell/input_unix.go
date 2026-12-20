//go:build unix

package shell

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// A blocking terminal read can outlive Close. Wait for input or the end of the
// cancellation pipe before each read.
func newTerminalInput(ctx context.Context, file *os.File) (terminalReader, func(), error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, nil, fmt.Errorf("opening terminal cancellation pipe: %w", err)
	}

	poll := []unix.PollFd{
		{Fd: int32(file.Fd()), Events: unix.POLLIN},
		{Fd: int32(reader.Fd()), Events: unix.POLLIN},
	}
	stop := context.AfterFunc(ctx, func() {
		_ = writer.Close()
	})
	closePipe := func() {
		if stop() {
			_ = writer.Close()
		}

		_ = reader.Close()
	}

	read := func(data []byte) (int, error) {
		for {
			_, err := unix.Poll(poll, -1)
			if errors.Is(err, unix.EINTR) {
				continue
			}
			if err != nil {
				return 0, fmt.Errorf("waiting for terminal input: %w", err)
			}
			if err := ctx.Err(); err != nil {
				return 0, fmt.Errorf("waiting for terminal input: %w", err)
			}
			return file.Read(data)
		}
	}

	return read, closePipe, nil
}
