package fds

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestSideOffset(t *testing.T) {
	const disk = "\x01*NINTENDO-HVC*"
	header := "FDS\x1a\x01" + string(make([]byte, 11))

	for _, tt := range []struct {
		name string

		input  string
		offset uint32
		valid  bool
	}{
		{"no file header", disk, 0, true},
		{"file header", header + disk, 16, true},
		{"data after signature", header + disk + "\x00", 16, true},
		{"empty", "", 0, false},
		{"incomplete magic", "FDS", 0, false},
		{"incomplete file header", "FDS\x1a", 16, false},
		{"file header only", header, 16, false},
		{"incomplete signature", disk[:10], 0, false},
		{"incomplete signature after file header", header + disk[:10], 16, false},
		{"other block code", "\x02" + disk[1:], 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			offset, valid := SideOffset([]byte(tt.input))
			assert.Equal(t, tt.valid, valid)
			assert.Equal(t, tt.offset, offset)
		})
	}
}

// HeaderSize must include the full signature after a file header.
func TestHeaderSize(t *testing.T) {
	image := make([]byte, HeaderSize)
	copy(image, fileHeaderMagic)
	copy(image[fileHeaderSize:], sideSignature)

	offset, valid := SideOffset(image)
	assert.True(t, valid)
	assert.Equal(t, uint32(fileHeaderSize), offset)
}
