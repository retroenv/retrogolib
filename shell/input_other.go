//go:build !unix && !windows

package shell

import (
	"context"
	"os"
)

// These platforms do not support raw terminal mode.
func newTerminalInput(_ context.Context, file *os.File) (terminalReader, func(), error) {
	return file.Read, func() {}, nil
}
