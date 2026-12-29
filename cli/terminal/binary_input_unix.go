//go:build unix

package terminal

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// openBinaryInput opens a file for reading. With O_NONBLOCK, the open of a named pipe does not wait
// for a writer. Thus openBinaryInput waits for the pipe data, and cancellation can stop this wait.
func openBinaryInput(ctx context.Context, name string) (*os.File, error) {
	file, err := os.OpenFile(name, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("opening binary input: %w", err)
	}

	info, err := file.Stat()
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}

	if info.Mode()&os.ModeNamedPipe != 0 {
		if err := waitForPipeInput(ctx, file); err != nil {
			return nil, errors.Join(err, file.Close())
		}
	}

	return file, nil
}

// waitForPipeInput waits for data or a writer disconnect. A read before the first writer opens the
// pipe can give EOF. Each wait has a short limit so that cancellation also works here.
func waitForPipeInput(ctx context.Context, file *os.File) error {
	const pollMillis = 20

	fds := []unix.PollFd{
		{
			Fd:     int32(file.Fd()),
			Events: unix.POLLIN,
		},
	}
	for ctx.Err() == nil {
		ready, err := unix.Poll(fds, pollMillis)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return fmt.Errorf("waiting for pipe input: %w", err)
		}
		if ready > 0 {
			return nil
		}
	}

	return fmt.Errorf("waiting for pipe input: %w", ctx.Err())
}
