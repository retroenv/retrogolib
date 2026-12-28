package memory

import (
	"fmt"
	"strconv"
	"strings"
)

// NumberBase removes the prefix of a number and returns the digits and the base. The prefixes $, 0x
// and 0X identify hexadecimal numbers and % identifies binary numbers. A number without a prefix has
// the default base. The function does not check the digits.
func NumberBase(text string, defaultBase int) (string, int) {
	switch {
	case strings.HasPrefix(text, "$"):
		return text[1:], 16
	case strings.HasPrefix(text, "%"):
		return text[1:], 2
	case strings.HasPrefix(text, "0x"), strings.HasPrefix(text, "0X"):
		return text[2:], 16
	default:
		return text, defaultBase
	}
}

// ParseUint reads an unsigned number of up to bitSize bits. It ignores white space around the number.
// See NumberBase for the prefixes. Use a default base of 10 or 16 for a number without a prefix.
func ParseUint(text string, defaultBase, bitSize int) (uint64, error) {
	digits, base := NumberBase(strings.TrimSpace(text), defaultBase)

	value, err := strconv.ParseUint(digits, base, bitSize)
	if err != nil {
		return 0, fmt.Errorf("parsing number %q: %w", text, err)
	}
	return value, nil
}
