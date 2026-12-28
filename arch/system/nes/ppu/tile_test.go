package ppu

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestTilePixel(t *testing.T) {
	tile := [TileBytes]byte{0: 0x80, 8: 1, 7: 1, 15: 1}
	assert.Equal(t, byte(1), TilePixel(&tile, 0, 0))
	assert.Equal(t, byte(2), TilePixel(&tile, 7, 0))
	assert.Equal(t, byte(0), TilePixel(&tile, 0, 7))
	assert.Equal(t, byte(3), TilePixel(&tile, 7, 7))
}

// The tile is the example of the 1/2 symbol in https://www.nesdev.org/wiki/PPU_pattern_tables.
func TestTilePixelSymbol(t *testing.T) {
	tile := [TileBytes]byte{
		0x41, 0xc2, 0x44, 0x48, 0x10, 0x20, 0x40, 0x80,
		0x01, 0x02, 0x04, 0x08, 0x16, 0x21, 0x42, 0x87,
	}
	rows := [TileWidth]string{
		"01000003",
		"11000030",
		"01000300",
		"01003000",
		"00030220",
		"00300002",
		"03000020",
		"30000222",
	}

	for y, row := range rows {
		for x := range TileWidth {
			assert.Equal(t, row[x]-'0', TilePixel(&tile, x, y), row)
		}
	}
}
