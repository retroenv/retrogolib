package memory

import (
	"strconv"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestNumberBase(t *testing.T) {
	for _, test := range []struct {
		input  string
		digits string
		base   int
	}{
		{"0", "0", 10},
		{"0b11", "0b11", 10},
		{"0008", "0008", 10},
		{"$ff", "ff", 16},
		{"0x1F", "1F", 16},
		{"0X01", "01", 16},
		{"0x", "", 16},
		{"%101", "101", 2},
		{"", "", 10},
	} {
		digits, base := NumberBase(test.input, 10)
		assert.Equal(t, test.digits, digits)
		assert.Equal(t, test.base, base)
	}
}

func TestParseUint(t *testing.T) {
	for _, test := range []struct {
		input       string
		defaultBase int
		want        uint64
	}{
		{"10", 10, 10},
		{"10", 16, 0x10},
		{"C000", 16, 0xc000},
		{" $C000 ", 10, 0xc000},
		{"0xc000", 10, 0xc000},
		{"0XFFFF", 16, 0xffff},
		{"%101", 16, 5},
	} {
		value, err := ParseUint(test.input, test.defaultBase, 16)
		assert.NoError(t, err, test.input)
		assert.Equal(t, test.want, value)
	}

	for _, input := range []string{"", "$", "%", "%2", "$-1", "+1", "C000", "$$10", "0x 1"} {
		_, err := ParseUint(input, 10, 16)
		assert.ErrorIs(t, err, strconv.ErrSyntax, input)
	}

	_, err := ParseUint("$10000", 10, 16)
	assert.ErrorIs(t, err, strconv.ErrRange)
}
