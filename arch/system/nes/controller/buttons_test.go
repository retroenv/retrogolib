package controller

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestParse(t *testing.T) {
	for text, want := range map[string]byte{
		"a":          0x01,
		"B":          0x02,
		"start":      0x08,
		"a+right":    0x81,
		"up,select":  0x14,
		"left right": 0xc0,
		"a+a":        0x01,
		"none":       0,
		"release":    0,
		"81":         0x81,
		"0x20":       0x20,
		"$8":         0x08,
		"0a":         0x0a,
		"0xA":        0x0a,
		"$b":         0x0b,
		"ff":         0xff,
	} {
		got, err := Parse(text)
		assert.NoError(t, err, text)
		assert.Equal(t, want, got, text)
	}

	invalid := []string{
		"", " ,+", "jump", "a+jump", "none+a", "none none", "81+up",
		"123", "001", "0x001", "0xzz", "0x", "$", "0x$81",
	}
	for _, text := range invalid {
		_, err := Parse(text)
		assert.Error(t, err, text)
	}

	// A release name is a known name, but it is valid only alone.
	for text, word := range map[string]string{
		"none+a":    "none",
		"a,Release": "release",
		"none none": "none",
	} {
		_, err := Parse(text)
		assert.ErrorContains(t, err, `"`+word+`" cannot be combined with other names`, text)
	}
}

func TestFormat(t *testing.T) {
	assert.Equal(t, "none", Format(0))
	assert.Equal(t, "A+B+Select+Start+Up+Down+Left+Right", Format(0xff))

	// Parse reads each text from Format.
	for mask := range 256 {
		text := Format(byte(mask))
		got, err := Parse(text)
		assert.NoError(t, err, text)
		assert.Equal(t, byte(mask), got, text)
	}
}

func TestNamesAndChoices(t *testing.T) {
	choices := []string{"a", "b", "select", "start", "up", "down", "left", "right", "none", "release"}
	names := choices[:8]
	assert.Equal(t, names, Names())
	assert.Equal(t, choices, Choices())

	for bit, name := range names {
		got, err := Parse(name)
		assert.NoError(t, err)
		assert.Equal(t, byte(1<<bit), got, name)
	}
}

func TestButton(t *testing.T) {
	// This compiles only if the constants have the byte type.
	mask := A | Right
	assert.Equal(t, "A+Right", Format(mask))

	for bit, mask := range []byte{A, B, Select, Start, Up, Down, Left, Right} {
		assert.Equal(t, byte(1<<bit), mask)
		name, ok := Name(mask)
		assert.True(t, ok)
		assert.Equal(t, Names()[bit], name)
		got, ok := Button(Format(mask))
		assert.True(t, ok)
		assert.Equal(t, mask, got)
	}

	for _, text := range []string{"", " a ", "none", "release", "0x01", "ff", "a+b", "jump"} {
		mask, ok := Button(text)
		assert.False(t, ok, text)
		assert.Equal(t, byte(0), mask)
	}
	for _, mask := range []byte{0, A | B, 0xff} {
		name, ok := Name(mask)
		assert.False(t, ok)
		assert.Equal(t, "", name)
	}
}

func TestPressed(t *testing.T) {
	for mask := range 256 {
		var want []string
		for bit, name := range Names() {
			if mask&(1<<bit) != 0 {
				want = append(want, name)
			}
		}
		assert.Equal(t, want, Pressed(byte(mask)))
	}
}
