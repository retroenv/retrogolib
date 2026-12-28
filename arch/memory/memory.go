// Package memory parses numbers, addresses and byte strings, prints memory and compares samples.
package memory

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// AddressType permits address types of different widths. A tool can use its own type, for example
// a 16-bit CPU address with a special JSON format.
type AddressType interface {
	~uint16 | ~uint32 | ~uint64
}

// Address is a 32-bit byte address that accepts numbers and strings in JSON.
type Address uint32

// Change gives the values of one byte in two memory samples.
type Change[A AddressType] struct {
	Address A    `json:"address"`
	After   byte `json:"after"`
	Before  byte `json:"before"`
}

// JSONSchema describes the accepted address forms.
func (Address) JSONSchema() json.RawMessage {
	return json.RawMessage(`{"type":["integer","string"]}`)
}

// UnmarshalJSON accepts an integer or a string with a decimal, hexadecimal or binary number.
// See NumberBase for the prefixes.
func (addr *Address) UnmarshalJSON(data []byte) error {
	text := string(data)

	if strings.HasPrefix(text, `"`) {
		if err := json.Unmarshal(data, &text); err != nil {
			return fmt.Errorf("decoding address: %w", err)
		}
	}

	value, err := ParseUint(text, 10, 32)
	if err != nil {
		return fmt.Errorf("decoding address: %w", err)
	}

	*addr = Address(value)

	return nil
}

// DecodeHex reads up to maximum bytes from hexadecimal text. It ignores white space.
func DecodeHex(text string, maximum int) ([]byte, error) {
	compact := strings.Join(strings.Fields(text), "")

	// Two digits make one byte. Round up for an odd number of digits. Do not compare the number of
	// digits with 2*maximum, because this product can overflow.
	byteCount := len(compact)/2 + len(compact)%2
	if byteCount > maximum {
		return nil, fmt.Errorf("hex data exceeds %d bytes", maximum)
	}

	data, err := hex.DecodeString(compact)
	if err != nil {
		return nil, fmt.Errorf("decoding hex data: %w", err)
	}

	return data, nil
}

// DecodeNonEmptyHex reads 1 to maximum bytes from hexadecimal text.
func DecodeNonEmptyHex(text string, maximum int) ([]byte, error) {
	data, err := DecodeHex(text, maximum)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("length must be between 1 and %d bytes", maximum)
	}
	return data, nil
}

// Diff returns the first limit changes in address order and the total number
// of changed bytes. The samples must cover the same address range.
func Diff[A AddressType](base A, before, after []byte, limit int) ([]Change[A], int, error) {
	switch {
	case len(before) != len(after):
		return nil, 0, errors.New("memory samples have different lengths")
	case !Fits(base, len(after)):
		return nil, 0, errors.New("memory range exceeds the address space")
	case limit < 0:
		return nil, 0, errors.New("change limit must not be negative")
	}

	changes := make([]Change[A], 0, min(limit, len(after)))
	count := 0

	for index, value := range after {
		if before[index] == value {
			continue
		}

		count++
		if len(changes) < limit {
			changes = append(changes, Change[A]{
				Address: base + A(index),
				After:   value,
				Before:  before[index],
			})
		}
	}

	return changes, count, nil
}

// Fits reports whether length bytes from addr fit in the address space of the type.
func Fits[A AddressType](addr A, length int) bool {
	if length <= 0 {
		return length == 0
	}

	// Compare offsets to prevent overflow at the last address.
	maxOffset := ^A(0) - addr
	return uint64(length-1) <= uint64(maxOffset)
}
