package terminal

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
)

// blockedReader blocks each Read until the test ends. It ignores Close, as a read from
// os.Stdin on a blocking pipe does.
type blockedReader struct {
	release chan struct{}
}

func (r blockedReader) Read([]byte) (int, error) {
	<-r.release
	return 0, io.EOF
}

// assertStops checks that a blocked operation ends with the target error.
func assertStops(t *testing.T, done <-chan error, target error) {
	t.Helper()

	select {
	case err := <-done:
		assert.ErrorIs(t, err, target)
	case <-time.After(5 * time.Second):
		t.Fatal("the operation did not stop")
	}
}

func TestInterruptibleReaderCloseStopsBlockedRead(t *testing.T) {
	source := blockedReader{release: make(chan struct{})}
	defer close(source.release)

	reader := NewReader(source)
	done := make(chan error, 1)
	go func() {
		_, err := reader.Read(make([]byte, 1))
		done <- err
	}()

	assert.NoError(t, reader.Close())

	assertStops(t, done, io.ErrClosedPipe)
}

func TestInterruptibleReaderPassesDataAndEOF(t *testing.T) {
	reader := NewReader(strings.NewReader("line\n"))

	data, err := io.ReadAll(reader)
	assert.NoError(t, err)
	assert.Equal(t, "line\n", string(data))
	assert.NoError(t, reader.Close())
}
