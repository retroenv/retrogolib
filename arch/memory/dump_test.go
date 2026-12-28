package memory

import (
	"bytes"
	"io"
	"math"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestDump(t *testing.T) {
	data := []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0xff}
	var output bytes.Buffer

	assert.NoError(t, Dump(&output, 0x2000, data))
	assert.Equal(t, "00002000: 00 01 02 03 04 05 06 07 08 09 0a 0b 0c 0d 0e 0f\n00002010: ff\n", output.String())
}

func TestDumpAddressWrap(t *testing.T) {
	var output bytes.Buffer
	assert.NoError(t, Dump(&output, math.MaxUint64, make([]byte, 17)))
	assert.Equal(t, "ffffffffffffffff: 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00\n0000000f: 00\n", output.String())
}

func TestDumpError(t *testing.T) {
	reader, writer := io.Pipe()
	assert.NoError(t, reader.Close())

	assert.ErrorIs(t, Dump(writer, 0, []byte{1}), io.ErrClosedPipe)
}
