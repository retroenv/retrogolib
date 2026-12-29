//go:build !windows

package terminal

import "io"

// supportsEscapes reports if the stream is a terminal that accepts escape sequences.
func supportsEscapes(stream io.Writer) bool {
	return IsTerminal(stream)
}

// stopConsoleRead does nothing, because Close does not wait for a blocked terminal read here.
func stopConsoleRead(io.Reader, <-chan struct{}) {}
