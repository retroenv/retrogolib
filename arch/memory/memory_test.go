package memory

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestAddress(t *testing.T) {
	tests := []struct {
		input string
		want  Address
	}{
		{
			input: "0",
		},
		{
			input: "4294967295",
			want:  0xffffffff,
		},
		{
			input: `"0x1800020"`,
			want:  0x1800020,
		},
		{
			input: `"$1800020"`,
			want:  0x1800020,
		},
		{
			input: `"0X1800020"`,
			want:  0x1800020,
		},
		{
			input: `"16"`,
			want:  16,
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			var address Address
			assert.NoError(t, json.Unmarshal([]byte(tt.input), &address))
			assert.Equal(t, tt.want, address)
		})
	}

	for _, input := range []string{"null", "-1", "4294967296", "1.5", "true", `""`, `"0x100000000"`} {
		t.Run(input, func(t *testing.T) {
			address := Address(42)
			assert.Error(t, json.Unmarshal([]byte(input), &address))
			assert.Equal(t, Address(42), address)
		})
	}
}

func TestAddressSchema(t *testing.T) {
	assert.Equal(t, `{"type":["integer","string"]}`, string(Address(0).JSONSchema()))
}

func TestAddressJSON(t *testing.T) {
	var address Address
	assert.NoError(t, json.Unmarshal([]byte(`"  $ffff  "`), &address))
	data, err := json.Marshal(address)
	assert.NoError(t, err)
	assert.Equal(t, "65535", string(data))

	// Invalid input does not change the address.
	assert.Error(t, address.UnmarshalJSON([]byte(`"123`)))
	assert.Equal(t, Address(0xffff), address)
}

func TestFits(t *testing.T) {
	assert.True(t, Fits(uint16(0xffff), 1))
	assert.False(t, Fits(uint16(0xffff), 2))
	assert.True(t, Fits(uint16(0), 0x10000))
	assert.False(t, Fits(uint16(0), 0x10001))

	assert.True(t, Fits(Address(0xffffffff), 1))
	assert.False(t, Fits(Address(0xffffffff), 2))

	assert.True(t, Fits(uint64(math.MaxUint64), 1))
	assert.False(t, Fits(uint64(math.MaxUint64), 2))

	assert.True(t, Fits(Address(0xffffffff), 0))
	assert.False(t, Fits(Address(0), -1))
}

func TestDecodeHex(t *testing.T) {
	data, err := DecodeHex(" ", 0)
	assert.NoError(t, err)
	assert.Equal(t, []byte{}, data)

	data, err = DecodeHex("00\nA5\tff", 3)
	assert.NoError(t, err)
	assert.Equal(t, []byte{0, 0xa5, 255}, data)

	data, err = DecodeHex("f f", math.MaxInt)
	assert.NoError(t, err)
	assert.Equal(t, []byte{255}, data)

	_, err = DecodeHex("00a5ff", 2)
	assert.ErrorContains(t, err, "exceeds 2 bytes")

	_, err = DecodeHex("00a5f", 2)
	assert.ErrorContains(t, err, "exceeds 2 bytes")

	_, err = DecodeHex("a", 1)
	assert.ErrorContains(t, err, "odd length")

	_, err = DecodeHex("zz", 1)
	assert.ErrorContains(t, err, "decoding hex data")
}

func TestDecodeNonEmptyHex(t *testing.T) {
	data, err := DecodeNonEmptyHex("00 A5", 2)
	assert.NoError(t, err)
	assert.Equal(t, []byte{0, 0xa5}, data)

	for _, input := range []string{"", " \t", "zz", "0", "000102"} {
		_, err := DecodeNonEmptyHex(input, 2)
		assert.Error(t, err, input)
	}
}

func TestDiff(t *testing.T) {
	before := []byte{0x10, 0x12, 0x14, 0x16}
	after := []byte{0x10, 0x13, 0x15, 0x17}

	// The count includes the change that the limit removes from the list.
	changes, count, err := Diff(Address(0xfffc), before, after, 2)
	assert.NoError(t, err)
	assert.Equal(t, 3, count)
	assert.Equal(t, []Change[Address]{
		{Address: 0xfffd, After: 0x13, Before: 0x12},
		{Address: 0xfffe, After: 0x15, Before: 0x14},
	}, changes)

	changes, count, err = Diff(Address(0), before, before, 2)
	assert.NoError(t, err)
	assert.Equal(t, 0, count)
	assert.Equal(t, []Change[Address]{}, changes)

	changes, count, err = Diff(Address(0xfffffffc), before, after, 0)
	assert.NoError(t, err)
	assert.Equal(t, 3, count)
	assert.Equal(t, []Change[Address]{}, changes)

	_, _, err = Diff(Address(0), before, after[:1], 2)
	assert.Error(t, err)

	_, _, err = Diff(Address(0xffffffff), before, after, 2)
	assert.Error(t, err)

	_, _, err = Diff(Address(0), before, after, -1)
	assert.Error(t, err)
}

// A tool can use its own address type. The range check uses the width of this type.
func TestDiffAddressType(t *testing.T) {
	type cpuAddress uint16

	changes, count, err := Diff(cpuAddress(0xfffe), []byte{1, 2}, []byte{1, 3}, 1)
	assert.NoError(t, err)
	assert.Equal(t, 1, count)
	assert.Equal(t, []Change[cpuAddress]{
		{Address: 0xffff, After: 3, Before: 2},
	}, changes)

	_, _, err = Diff(cpuAddress(0xffff), []byte{1, 2}, []byte{1, 3}, 1)
	assert.ErrorContains(t, err, "address space")
}
