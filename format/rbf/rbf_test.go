package rbf

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestCRC16KnownVector(t *testing.T) {
	t.Parallel()
	// The published check value for CRC-16/MODBUS.
	assert.Equal(t, uint16(0x4B37), crc16([]byte("123456789"), 0xFFFF))
}

func TestDetectFamily(t *testing.T) {
	t.Parallel()
	plain := syntheticCyclone2()
	bitstream, err := ParseCyclone2(plain)
	assert.NoError(t, err)

	tests := []struct {
		name string
		data []byte
		want Family
	}{
		{"cyclone 2 uncompressed", plain, FamilyCyclone2},
		{"cyclone 2 compressed", compressCyclone2(bitstream.Filler(), bitstream.Frames()), FamilyCyclone2},
		{"cyclone 4 uncompressed layout", syntheticRaw(), FamilyCyclone4},
		{"cyclone 4 compressed", compress(t, syntheticRaw(), false), FamilyCyclone4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			family, err := DetectFamily(tt.data)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, family)
		})
	}
}

func TestDetectFamilyRejectsUnknownHeaders(t *testing.T) {
	t.Parallel()
	fill := func(size int, tail ...byte) []byte {
		return append(bytes.Repeat([]byte{0xFF}, size), tail...)
	}
	tests := []struct {
		name    string
		data    []byte
		message string
	}{
		{"empty", nil, "no sync byte"},
		{"only fill", fill(64), "no sync byte"},
		{"other byte at the cyclone 2 offset", fill(16, 0x6B), "no sync byte"},
		{"other byte at the cyclone 4 offset", fill(32, 0x00), "no sync byte"},
		{"sync at the start", fill(0, 0x6A), "offset 0"},
		{"sync between the offsets", fill(17, 0x6A), "offset 17"},
		{"sync after the offsets", fill(33, 0x6A), "offset 33"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			family, err := DetectFamily(tt.data)
			assert.ErrorIs(t, err, ErrInvalid)
			assert.ErrorContains(t, err, tt.message)
			assert.Equal(t, Family(0), family)
		})
	}
}

func TestFamilyString(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Cyclone II", FamilyCyclone2.String())
	assert.Equal(t, "Cyclone IV E", FamilyCyclone4.String())
	assert.Equal(t, "Family(0)", Family(0).String())
}
