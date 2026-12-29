// Package terminal reads and writes text and binary data for command-line tools.
package terminal

import (
	"errors"
	"fmt"
	"io"
)

// NewReader returns a reader that can stop a blocked read when closed. Close also closes the source
// if the source has a Close method.
//
// Do not use it on the input of a cli/shell session. It reads ahead, also after Close, and can take
// the next command of the session.
func NewReader(source io.Reader) io.ReadCloser {
	reader, writer := io.Pipe()

	done := make(chan struct{})

	// CloseWithError passes the end of the source, or its error, to the pipe reader.
	go func() {
		defer close(done)

		_, err := io.Copy(writer, source)
		_ = writer.CloseWithError(err)
	}()

	return &interruptibleReader{
		done:   done,
		pipe:   reader,
		source: source,
	}
}

// interruptibleReader reads its source in a goroutine. Close stops a blocked Read at once,
// also when the source cannot stop a read. A read from os.Stdin on a blocking pipe or a
// terminal does not stop when the file closes. The goroutine can stay blocked in the source
// read until the process ends.
type interruptibleReader struct {
	done   <-chan struct{} // Closes when the goroutine ends.
	pipe   *io.PipeReader
	source io.Reader
}

// Read returns data from the source. After Close it returns an error.
func (r *interruptibleReader) Read(buff []byte) (int, error) {
	n, err := r.pipe.Read(buff)
	if err != nil && !errors.Is(err, io.EOF) {
		return n, fmt.Errorf("reading input: %w", err)
	}
	return n, err //nolint:wrapcheck // io.EOF must stay unwrapped for readers
}

// Close stops a blocked Read and closes the source when it is a closer.
func (r *interruptibleReader) Close() error {
	_ = r.pipe.Close()
	if closer, ok := r.source.(io.Closer); ok {
		stopConsoleRead(r.source, r.done)

		if err := closer.Close(); err != nil {
			return fmt.Errorf("closing input: %w", err)
		}
	}

	return nil
}
