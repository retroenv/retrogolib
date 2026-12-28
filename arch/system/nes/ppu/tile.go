package ppu

// TileWidth is in pixels. TileBytes includes both bit planes.
const (
	TileWidth = 8
	TileBytes = 2 * TileWidth
)

// TilePixel reads a two-bit color index. Coordinates start at the top left
// of the tile and must be in the range 0 through 7.
//
// A tile has two planes of eight bytes, one byte for each row. The first plane has the low bit of
// each color index and the second plane has the high bit. Bit 7 is the left pixel of the row.
// See https://www.nesdev.org/wiki/PPU_pattern_tables
func TilePixel(tile *[TileBytes]byte, x, y int) byte {
	shift := uint(TileWidth - 1 - x)
	low := tile[y] >> shift & 1
	high := tile[y+TileWidth] >> shift & 1

	return high<<1 | low
}
