package rbf

import (
	"fmt"
	"io"
)

const (
	nibbleBits = 4
	nibbleMask = 0x0F
	paddingNib = 0x0F
)

// nibbleReader decodes the compression that both FPGA families use. It reads a byte slice as
// nibbles, low nibble of each byte first.
//
// The coding leaves out zero nibbles. Each 2 output bytes start with a key nibble: bits 0 and 1
// mark the low and high nibble of the first byte as present, bits 2 and 3 the same for the second.
// The present nibbles follow the key in that order.
type nibbleReader struct {
	data []byte
	pos  int
}

// decode fills dst and returns the number of bytes it decoded before the end of dst or an error.
// An odd final byte still has a full key, but only the nibbles of that byte follow it.
func (r *nibbleReader) decode(dst []byte) (int, error) {
	var key byte
	for pos := range dst {
		if pos%2 == 0 {
			next, err := r.next()
			if err != nil {
				return pos, fmt.Errorf("reading key for output byte %d: %w", pos, err)
			}
			key = next
		}

		value, err := r.decodeByte(key)
		if err != nil {
			return pos, fmt.Errorf("reading output byte %d: %w", pos, err)
		}
		dst[pos] = value
		key >>= 2
	}

	return len(dst), nil
}

// finish checks the end of the stream. One 0xF nibble can pad the stream to a whole byte, and
// finish reports whether it is present.
func (r *nibbleReader) finish() (bool, error) {
	remaining := 2*len(r.data) - r.pos
	if remaining == 0 {
		return false, nil
	}
	if remaining > 1 {
		return false, fmt.Errorf("%d unexpected nibbles after the end of the stream", remaining)
	}
	value, err := r.next()
	if err != nil {
		return false, err
	}
	if value != paddingNib {
		return false, fmt.Errorf("padding nibble is 0x%X, want 0x%X", value, paddingNib)
	}
	return true, nil
}

// decodeByte builds a byte from the nibbles marked in the two low bits of key.
func (r *nibbleReader) decodeByte(key byte) (byte, error) {
	var result byte
	for shift := range 2 {
		if key>>shift&1 == 0 {
			continue
		}
		value, err := r.next()
		if err != nil {
			return 0, err
		}
		result |= value << (shift * nibbleBits)
	}

	return result, nil
}

func (r *nibbleReader) next() (byte, error) {
	index := r.pos / 2
	if index >= len(r.data) {
		return 0, io.ErrUnexpectedEOF
	}
	value := r.data[index]
	if r.pos%2 == 1 {
		value >>= nibbleBits
	}

	r.pos++

	return value & nibbleMask, nil
}
