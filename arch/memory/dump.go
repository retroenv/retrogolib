package memory

import (
	"fmt"
	"io"
	"slices"
)

// Dump writes up to 16 bytes per line. Each line starts with the address of its first byte.
func Dump(output io.Writer, address uint64, data []byte) error {
	const bytesPerLine = 16

	for row := range slices.Chunk(data, bytesPerLine) {
		if _, err := fmt.Fprintf(output, "%08x: % x\n", address, row); err != nil {
			return fmt.Errorf("writing memory dump: %w", err)
		}

		address += uint64(len(row))
	}

	return nil
}
