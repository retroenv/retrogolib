//go:build !unix && !windows

package terminal

import (
	"context"
	"fmt"
	"os"
)

// openBinaryInput opens a file for reading.
func openBinaryInput(_ context.Context, name string) (*os.File, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, fmt.Errorf("opening binary input: %w", err)
	}
	return file, nil
}
