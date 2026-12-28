// Package ppu selects the visible NES nametables and reads the pixels of pattern table tiles.
package ppu

const (
	screenHeight   = 240
	showBackground = 0x08 // The PPUMASK bit that enables the background.
)

// VisibleNametables returns the logical nametable numbers for a fixed scroll
// position. Use PPUCTRL, PPUMASK and the two PPUSCROLL values in that order.
// The result starts with the base table. It is empty if the background is off.
//
// Bit 0 of a table number selects the left or right table. Bit 1 selects the upper or lower table.
// The cartridge maps the logical tables to memory. This function does not apply that mapping.
func VisibleNametables(control, mask, scrollX, scrollY byte) []int {
	if mask&showBackground == 0 {
		return nil
	}

	// A scroll position that is not zero also shows a part of the next table in that direction.
	base := int(control & 3)
	tables := []int{base}
	if scrollX > 0 {
		tables = append(tables, base^1)
	}

	// A vertical scroll of 240 or more stays in the same table.
	// See https://www.nesdev.org/wiki/PPU_scrolling
	if scrollY > 0 && scrollY < screenHeight {
		tables = append(tables, base^2)
		if scrollX > 0 {
			tables = append(tables, base^3)
		}
	}

	return tables
}
