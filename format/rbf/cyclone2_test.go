package rbf

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestParseCyclone2Uncompressed(t *testing.T) {
	t.Parallel()
	file := syntheticCyclone2()
	assert.Len(t, file, 158224)

	bitstream, err := ParseCyclone2(file)
	assert.NoError(t, err)
	assert.False(t, bitstream.Header.Compressed)
	assert.Equal(t, uint32(8*len(file)), bitstream.Header.LengthField)
	assert.Equal(t, bytes.Repeat([]byte{0x01}, 79), bitstream.Filler())
	assert.Len(t, bitstream.Frames(), 1295*122)
	assert.Equal(t, file[0xC6:len(file)-36], bitstream.Frames())
}

func TestParseCyclone2Compressed(t *testing.T) {
	t.Parallel()
	want, err := ParseCyclone2(syntheticCyclone2())
	assert.NoError(t, err)

	// The decoded filler has no fixed length, so the reader has to find the first frame.
	for _, size := range []int{0, 70, 79, 128} {
		filler := bytes.Repeat([]byte{0x01}, size)
		bitstream, err := ParseCyclone2(compressCyclone2(filler, want.Frames()))
		assert.NoError(t, err)
		assert.True(t, bitstream.Header.Compressed)
		assert.Len(t, bitstream.Filler(), size)
		assert.True(t, bytes.Equal(want.Frames(), bitstream.Frames()))
		assert.Equal(t, want.Stats(), bitstream.Stats())
	}
}

func TestParseCyclone2RejectsLongFiller(t *testing.T) {
	t.Parallel()
	want, err := ParseCyclone2(syntheticCyclone2())
	assert.NoError(t, err)

	_, err = ParseCyclone2(compressCyclone2(make([]byte, 129), want.Frames()))
	assert.ErrorIs(t, err, ErrInvalid)
	assert.ErrorContains(t, err, "no frame offset")
}

// The bitstream of an uncompressed file shared its memory with the input, so a caller that used its read buffer again
// changed the parsed result. The parser now copies the data.
func TestParseCyclone2CopiesInput(t *testing.T) {
	t.Parallel()
	file := syntheticCyclone2()
	want := bytes.Clone(file[0xC6 : len(file)-36])

	bitstream, err := ParseCyclone2(file)
	assert.NoError(t, err)
	clear(file)
	assert.True(t, bytes.Equal(want, bitstream.Frames()))
	assert.Equal(t, bytes.Repeat([]byte{0x01}, 79), bitstream.Filler())
}

func TestCyclone2StatsCountsFabricFrames(t *testing.T) {
	t.Parallel()
	data := make([]byte, 1295*122)
	// The 24 configuration frames and the check words do not count.
	data[24*122-1] = 0xFF
	data[24*122+120] = 0xFF
	data[24*122] = 0x81
	data[1294*122+119] = 0x10

	bitstream := &Cyclone2Bitstream{frames: data}
	assert.Equal(t, Stats{
		SetBits:       3,
		NonZeroFrames: 2,
	}, bitstream.Stats())
}

func TestParseCyclone2RejectsDamage(t *testing.T) {
	t.Parallel()
	plain := syntheticCyclone2()
	valid, err := ParseCyclone2(plain)
	assert.NoError(t, err)
	compressed := compressCyclone2(valid.Filler(), valid.Frames())

	flip := func(offset int, mask byte) func([]byte) []byte {
		return func(d []byte) []byte { d[offset] ^= mask; return d }
	}
	tests := []struct {
		name    string
		source  []byte
		mutate  func([]byte) []byte
		message string
	}{
		{"truncated", plain, func(d []byte) []byte { return d[:len(d)-1] }, "uncompressed size"},
		{"preamble", plain, flip(0, 1), "preamble"},
		{"sync", plain, flip(0x10, 1), "sync byte"},
		{"option copy", plain, flip(0x19, 1), "option words differ"},
		{"option zero", plain, flip(0x2b, 1), "option region"},
		{"option fill", plain, flip(0x2c, 1), "option region"},
		{"length field", plain, func(d []byte) []byte {
			copy(d, cyclone2Header(1, 8*158224+1))
			return d
		}, "length field"},
		{"header crc", plain, flip(0x50, 1), "header crc"},
		{"filler", plain, flip(0x77, 3), "filler byte"},
		{"first replica", plain, flip(0xC6, 1), "copies differ"},
		{"last replica", plain, flip(0xC6+3, 1), "copies differ"},
		{"cff frame", plain, func(d []byte) []byte {
			// Change all copies of a byte, so that only the CRC fails.
			for index := range 4 {
				d[0xC6+index] ^= 1
			}
			return d
		}, "crc failed on cff frame 0"},
		{"frame data", plain, flip(0xC6+24*122+10, 0x40), "crc failed on frame 24"},
		{"last frame crc", plain, flip(0xC6+1295*122-1, 1), "crc failed on frame 1294"},
		{"postamble", plain, flip(len(plain)-1, 1), "postamble"},
		{"compressed truncated", compressed, func(d []byte) []byte {
			// Keep the postamble valid, so that the missing data is what fails.
			return append(d[:len(d)-76], bytes.Repeat([]byte{0xFF}, 36)...)
		}, "no frame offset"},
		{"compressed minimum", compressed, func(d []byte) []byte { return d[:0xC6+36-1] }, "compressed minimum"},
		{"compressed data", compressed, flip(len(compressed)/2, 0x40), "no frame offset"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseCyclone2(tt.mutate(bytes.Clone(tt.source)))
			assert.ErrorIs(t, err, ErrInvalid)
			assert.ErrorContains(t, err, tt.message)
		})
	}
}

func TestParseCyclone2RejectsShortHeaders(t *testing.T) {
	t.Parallel()
	plain := syntheticCyclone2()
	for size := range 0x77 {
		_, err := ParseCyclone2(plain[:size:size])
		assert.ErrorIs(t, err, ErrInvalid)
	}
}

// syntheticCyclone2 builds an uncompressed EP2C5 file with random frame data and valid check words.
// Offsets are spelled out rather than taken from the implementation, as in the EP4CE6 tests.
func syntheticCyclone2() []byte {
	random := rand.New(rand.NewSource(1)) //nolint:gosec // deterministic test data
	frame := func() []byte {
		data := make([]byte, 122)
		for index := range 120 {
			if random.Intn(4) == 0 {
				data[index] = byte(random.Intn(256))
			}
		}
		binary.LittleEndian.PutUint16(data[120:], crc16(data[:120], 0xFE54))
		return data
	}

	file := cyclone2Header(1, 8*158224)
	file = append(file, bytes.Repeat([]byte{0x01}, 79)...)
	for range 6 {
		for _, value := range frame() {
			file = append(file, value, value, value, value)
		}
	}
	for range 1295 - 24 {
		file = append(file, frame()...)
	}

	return append(file, bytes.Repeat([]byte{0xFF}, 36)...)
}

// compressCyclone2 builds a compressed EP2C5 file.
func compressCyclone2(filler, data []byte) []byte {
	payload := packNibbles(encodeNibbles(append(bytes.Clone(filler), data...)))
	file := cyclone2Header(0, uint32(8*(0x77+len(payload)+36)))
	file = append(file, payload...)

	return append(file, bytes.Repeat([]byte{0xFF}, 36)...)
}

// cyclone2Header builds the bytes up to and including the header CRC. Bit 0 of flag is set for an
// uncompressed file.
func cyclone2Header(flag byte, length uint32) []byte {
	header := bytes.Repeat([]byte{0xFF}, 0x77)
	option := []byte{0x6A, flag, 0, 0, 0, 0, 0, 0, 0}
	binary.LittleEndian.PutUint32(option[5:], length)
	for index := range 3 {
		copy(header[0x10+9*index:], option)
	}
	header[0x2b] = 0
	binary.LittleEndian.PutUint16(header[0x75:], crc16(header[0x4d:0x75], 0xFFFF))

	return header
}
