package terminal

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestWriteBinaryKeepsExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.bin")
	assert.NoError(t, WriteBinary(&bytes.Buffer{}, path, []byte{1, 2}))
	data, err := os.ReadFile(path)
	assert.NoError(t, err)
	assert.Equal(t, []byte{1, 2}, data)

	assert.ErrorIs(t, WriteBinary(&bytes.Buffer{}, path, []byte{3}), os.ErrExist)
	data, err = os.ReadFile(path)
	assert.NoError(t, err)
	assert.Equal(t, []byte{1, 2}, data)
}

// shortWriter accepts one byte less than it gets and returns no error.
type shortWriter struct{}

func (shortWriter) Write(data []byte) (int, error) {
	return len(data) - 1, nil
}

func TestWriteBinaryStream(t *testing.T) {
	var output bytes.Buffer
	assert.NoError(t, WriteBinary(&output, "", []byte{0, 0xff}))
	assert.Equal(t, []byte{0, 0xff}, output.Bytes())

	assert.ErrorIs(t, WriteBinary(shortWriter{}, "", []byte{1, 2}), io.ErrShortWrite)
}

func TestReadBinaryStopsAtFirstExcessByte(t *testing.T) {
	source := strings.NewReader(strings.Repeat("x", 2049))

	_, err := ReadBinary(t.Context(), "-", source, 2047)

	assert.ErrorContains(t, err, "2047")
	// The read took one byte more than the limit, so one of the 2049 bytes is left.
	assert.Equal(t, 1, source.Len())
}

func TestReadBinaryStopsOnCancellation(t *testing.T) {
	source := blockedReader{release: make(chan struct{})}
	defer close(source.release)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := ReadBinary(ctx, "-", source, 10)
		done <- err
	}()
	cancel()

	assertStops(t, done, context.Canceled)
}

func TestReadBinary(t *testing.T) {
	data, err := ReadBinary(t.Context(), "-", strings.NewReader("abc"), 3)
	assert.NoError(t, err)
	assert.Equal(t, "abc", string(data))

	_, err = ReadBinary(t.Context(), "-", strings.NewReader(""), 3)
	assert.ErrorContains(t, err, "must contain 1 to 3 bytes")

	_, err = ReadBinary(t.Context(), "-", strings.NewReader("abc"), 0)
	assert.ErrorContains(t, err, "limit must be positive")

	_, err = ReadBinary(t.Context(), "-", nil, 3)
	assert.ErrorContains(t, err, "stdin is unavailable")
}

func TestReadBinaryFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "data")
	assert.NoError(t, os.WriteFile(name, []byte("abc"), 0o600))

	data, err := ReadBinary(t.Context(), name, nil, 3)
	assert.NoError(t, err)
	assert.Equal(t, "abc", string(data))

	_, err = ReadBinary(t.Context(), name, nil, 2)
	assert.ErrorContains(t, err, "must contain 1 to 2 bytes")

	_, err = ReadBinary(t.Context(), name+".missing", nil, 3)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestCheckOutput(t *testing.T) {
	name := filepath.Join(t.TempDir(), "data")
	assert.NoError(t, CheckOutput(name))

	assert.NoError(t, os.WriteFile(name, nil, 0o600))
	assert.ErrorIs(t, CheckOutput(name), os.ErrExist)

	// The parent is a file, not a directory.
	assert.ErrorContains(t, CheckOutput(filepath.Join(name, "data")), "creating binary output")
}
