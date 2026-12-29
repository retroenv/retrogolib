package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"time"
)

// ReadBinary reads from a file or from input when path is "-".
// It accepts 1 to limit bytes. Cancellation can close the input.
func ReadBinary(ctx context.Context, path string, input io.Reader, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("reading binary input: %w", err)
	}
	if limit <= 0 {
		return nil, errors.New("binary input limit must be positive")
	}

	if path != "-" {
		return readBinaryFile(ctx, path, limit)
	}
	if input == nil {
		return nil, errors.New("binary stdin is unavailable")
	}
	return readBinaryStream(ctx, input, limit)
}

// WriteBinary writes data to a new file or, without a path, to the output stream. It does not
// change an existing file.
func WriteBinary(output io.Writer, path string, data []byte) error {
	if path != "" {
		return writeNewFile(path, data)
	}

	count, err := output.Write(data)
	if err != nil {
		return fmt.Errorf("writing binary output: %w", err)
	}
	if count != len(data) {
		return io.ErrShortWrite
	}
	return nil
}

// CheckOutput reports an output path that WriteBinary cannot create. Call it before you get the
// data, because some sources give the data only one time.
func CheckOutput(path string) error {
	if path == "" {
		return nil
	}

	_, err := os.Lstat(path)
	if err == nil {
		return fmt.Errorf("creating binary output: %s: %w", path, fs.ErrExist)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("creating binary output: %w", err)
	}

	directory := filepath.Dir(path)
	info, err := os.Stat(directory)
	if err != nil {
		return fmt.Errorf("creating binary output: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("creating binary output: %s is not a directory", directory)
	}
	return nil
}

// readBinaryFile reads a file or a named pipe. Cancellation sets a deadline, which stops a blocked
// read of a pipe.
func readBinaryFile(ctx context.Context, path string, limit int) (_ []byte, err error) {
	file, err := openBinaryInput(ctx, path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	stop := context.AfterFunc(ctx, func() {
		_ = file.SetReadDeadline(time.Now())
	})
	defer stop()

	return readLimited(ctx, limitInput(file, limit), limit)
}

// readBinaryStream reads a stream such as os.Stdin. A close of os.Stdin does not stop a blocked
// read, so cancellation closes an interruptible reader instead.
func readBinaryStream(ctx context.Context, input io.Reader, limit int) ([]byte, error) {
	// The limit is inside the interruptible reader, because the goroutine of this reader copies
	// the input. The limit stops the goroutine after the first excess byte.
	source := limitInput(input, limit)

	// Keep the Close method of the input. The interruptible reader calls it.
	if closer, ok := input.(io.Closer); ok {
		source = struct {
			io.Reader
			io.Closer
		}{source, closer}
	}

	reader := NewReader(source)
	stop := context.AfterFunc(ctx, func() {
		_ = reader.Close()
	})
	defer stop()

	return readLimited(ctx, reader, limit)
}

// limitInput stops the input one byte after limit. The additional byte shows that the input is too
// large.
func limitInput(input io.Reader, limit int) io.Reader {
	maxRead := int64(limit)
	if maxRead < math.MaxInt64 {
		maxRead++
	}

	return io.LimitReader(input, maxRead)
}

// readLimited reads all data from the source, which must have 1 to limit bytes.
func readLimited(ctx context.Context, source io.Reader, limit int) ([]byte, error) {
	data, err := io.ReadAll(source)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("reading binary input: %w", ctx.Err())
	}
	if err != nil {
		return nil, fmt.Errorf("reading binary input: %w", err)
	}
	if len(data) == 0 || len(data) > limit {
		return nil, fmt.Errorf("binary input must contain 1 to %d bytes", limit)
	}

	return data, nil
}

// writeNewFile creates a file and writes the data. After an error it removes the file.
func writeNewFile(path string, data []byte) (err error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("creating binary output: %w", err)
	}

	defer func() {
		err = errors.Join(err, file.Close())
		// O_EXCL created this file. Remove an incomplete file so that a retry can use the path.
		if err != nil {
			err = errors.Join(err, os.Remove(path))
		}
	}()

	if _, err := file.Write(data); err != nil {
		return fmt.Errorf("writing binary output: %w", err)
	}
	return nil
}
