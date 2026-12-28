package ppu

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestVisibleNametables(t *testing.T) {
	for _, tt := range []struct {
		name string

		control byte
		mask    byte
		scrollX byte
		scrollY byte
		tables  []int
	}{
		{"sprites only", 3, 0x10, 1, 1, nil},
		{"no scroll", 0xff, 0x08, 0, 0, []int{3}},
		{"horizontal", 0, 0x08, 1, 0, []int{0, 1}},
		{"vertical", 1, 0x08, 0, 1, []int{1, 3}},
		{"both", 2, 0x1e, 1, 1, []int{2, 3, 0, 1}},
		{"last line", 0, 0x08, 0, 239, []int{0, 2}},
		{"attribute lines", 0, 0x08, 0, 240, []int{0}},
		{"horizontal and attribute lines", 2, 0x08, 1, 255, []int{2, 3}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tables := VisibleNametables(tt.control, tt.mask, tt.scrollX, tt.scrollY)
			assert.Equal(t, tt.tables, tables)
		})
	}
}
