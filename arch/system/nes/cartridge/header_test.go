package cartridge

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestParseHeader(t *testing.T) {
	// Ignore the NES 2.0 fields in an iNES file.
	raw := []byte("NES\x1a\x02\x01\x52\x40\xb2\x11\x00\x00\x00\x00\x00\x00")
	header, ok := ParseHeader(raw)
	assert.True(t, ok)
	assert.Equal(t, Header{
		MapperID: 69,

		Battery: true,
		CHRSize: 0x2000,
		PRGSize: 0x8000,
	}, header)

	raw[7] |= 8
	header, ok = ParseHeader(raw)
	assert.True(t, ok)
	assert.Equal(t, Header{
		NES2: true,

		MapperID:  0x245,
		Submapper: 11,

		Battery: true,
		CHRSize: 0x202000,
		PRGSize: 0x408000,
	}, header)

	_, ok = ParseHeader(raw[:15])
	assert.False(t, ok)
	raw[3] = 0
	_, ok = ParseHeader(raw)
	assert.False(t, ok)
}

// The exponent form limits the exponent to 60 to prevent an overflow.
func TestParseHeaderExponentClamp(t *testing.T) {
	for _, test := range []struct {
		low  byte
		want uint64
	}{
		{0xf0, 1 << 60},
		{0xfc, 1 << 60},
		{0xfd, 3 << 60},
		{0xed, 3 << 59},
	} {
		header, ok := ParseHeader([]byte{'N', 'E', 'S', 0x1a, test.low, test.low, 0, 8, 0, 0xff, 0, 0, 0, 0, 0, 0})
		assert.True(t, ok)
		assert.Equal(t, test.want, header.PRGSize)
		assert.Equal(t, test.want, header.CHRSize)
	}
}

func TestHeaderAndLoadFile(t *testing.T) {
	for _, flags := range []byte{0x40, 0x48} {
		data := make([]byte, HeaderSize+prgROMSizeUnit+chrROMSizeUnit)
		copy(data, []byte{'N', 'E', 'S', 0x1a, 1, 1, 0x52, flags, 0xb2})
		data[12] = 1
		h, ok := ParseHeader(data[:HeaderSize])
		assert.True(t, ok)
		c, err := LoadFile(bytes.NewReader(data))
		assert.NoError(t, err)
		assert.Equal(t, h.MapperID, c.Mapper)
		assert.Equal(t, h.Battery, c.Battery != 0)
		assert.Equal(t, h.NES2, c.NES2 != nil)
		assert.Equal(t, h.PRGSize, uint64(len(c.PRG)))
		assert.Equal(t, h.CHRSize, uint64(len(c.CHR)))
		if h.NES2 {
			assert.Equal(t, uint16(0x245), h.MapperID)
			assert.Equal(t, h.Submapper, c.NES2.Submapper)
		} else {
			assert.Equal(t, uint16(5), h.MapperID)
		}
	}
}

func TestOversizedHeader(t *testing.T) {
	for _, high := range []byte{15, 0xf0} {
		data := [HeaderSize]byte{'N', 'E', 'S', 0x1a, 108, 108, 0, 8, 0, high}
		h, ok := ParseHeader(data[:])
		assert.True(t, ok)
		assert.Equal(t, uint64(1<<27), max(h.PRGSize, h.CHRSize))
		_, err := LoadFile(bytes.NewReader(data[:]))
		assert.ErrorIs(t, err, errROMSize)
	}
}
