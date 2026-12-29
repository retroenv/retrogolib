package terminal

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"sync"

	"golang.org/x/term"
)

// Confirmation returns a line reader for a terminal and nil for other inputs. Each call of the line
// reader returns the next answer of the user with its line break. Cancellation stops the call
// and closes the input.
//
// Do not use it in a cli/shell session. It can take the next command of the session. Use the
// confirmation function that the session gives to each command.
func Confirmation(ctx context.Context, input io.Reader) func() (string, error) {
	if !IsTerminal(input) {
		return nil
	}

	var (
		mu     sync.Mutex
		reader io.ReadCloser
		lines  *bufio.Reader
	)

	return func() (string, error) {
		mu.Lock()
		defer mu.Unlock()

		// Start only on the first prompt. Keep buffered input for the next prompt.
		if reader == nil {
			reader = NewReader(input)
			lines = bufio.NewReader(reader)
		}

		// A close of os.Stdin does not stop a blocked read, so cancellation closes the
		// interruptible reader instead.
		stop := context.AfterFunc(ctx, func() {
			_ = reader.Close()
		})
		defer stop()

		answer, err := lines.ReadString('\n')
		if ctx.Err() != nil {
			return "", fmt.Errorf("reading confirmation: %w", ctx.Err())
		}
		return answer, err //nolint:wrapcheck // callers compare the result with io.EOF
	}
}

// IsTerminal reports if the stream is a terminal.
func IsTerminal(stream any) bool {
	file, ok := stream.(*os.File)
	if !ok {
		return false
	}

	// A character device such as /dev/null is not a terminal.
	return term.IsTerminal(int(file.Fd()))
}
