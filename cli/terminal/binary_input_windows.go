package terminal

import (
	"context"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// openBinaryInput opens a file for reading. Only a handle with overlapped I/O has a read deadline,
// which cancellation uses to stop a blocked read of a named pipe.
func openBinaryInput(_ context.Context, name string) (*os.File, error) {
	file, err := os.OpenFile(name, os.O_RDONLY|windows.O_FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, fmt.Errorf("opening binary input: %w", err)
	}
	return file, nil
}
