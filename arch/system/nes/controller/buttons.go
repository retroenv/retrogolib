// Package controller converts NES button names to byte masks and back.
// Bit 0 is A. Bit 7 is Right. See https://www.nesdev.org/wiki/Standard_controller.
package controller

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Each standard controller button has one bit in the mask.
const (
	A byte = 1 << iota
	B
	Select
	Start
	Up
	Down
	Left
	Right
)

var (
	buttons = [...]struct {
		mask  byte
		name  string
		label string
	}{
		{A, "a", "A"},
		{B, "b", "B"},
		{Select, "select", "Select"},
		{Start, "start", "Start"},
		{Up, "up", "Up"},
		{Down, "down", "Down"},
		{Left, "left", "Left"},
		{Right, "right", "Right"},
	}

	releaseNames = []string{"none", "release"}
)

// Button returns the bit for one button name in any case.
// It rejects spaces, combinations, release names and hexadecimal masks.
func Button(name string) (byte, bool) {
	name = strings.ToLower(name)
	for _, button := range buttons {
		if name == button.name {
			return button.mask, true
		}
	}

	return 0, false
}

// Name returns the lowercase name for a single button bit.
// It returns false if the mask has zero or multiple bits set.
func Name(mask byte) (string, bool) {
	for _, button := range buttons {
		if mask == button.mask {
			return button.name, true
		}
	}

	return "", false
}

// Pressed returns the lowercase names of the pressed buttons in bit order.
// It returns nil for a zero mask.
func Pressed(mask byte) []string {
	var names []string
	for _, button := range buttons {
		if mask&button.mask != 0 {
			names = append(names, button.name)
		}
	}

	return names
}

// Names returns the lowercase button names in bit order.
func Names() []string {
	return Pressed(0xff)
}

// Choices returns all names that Parse accepts, including the names for a zero mask.
func Choices() []string {
	return append(Names(), releaseNames...)
}

// Format joins the pressed buttons with +. It returns "none" for a zero mask.
func Format(mask byte) string {
	if mask == 0 {
		return releaseNames[0]
	}

	var names []string
	for _, button := range buttons {
		if mask&button.mask != 0 {
			names = append(names, button.label)
		}
	}

	return strings.Join(names, "+")
}

// Parse accepts button names in any case. Separate the names with +, a comma
// or a space. Use "none" or "release" alone to clear all buttons. A single word can
// also be a hexadecimal byte with an optional 0x or $ prefix. A and B alone
// are button names. Use 0xA or 0xB for the hexadecimal values.
func Parse(text string) (byte, error) {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return r == '+' || r == ',' || r == ' '
	})
	if len(words) == 0 {
		return 0, fmt.Errorf("no buttons in %q", text)
	}
	if len(words) == 1 && slices.Contains(releaseNames, words[0]) {
		return 0, nil
	}

	var mask byte
	for _, word := range words {
		button, ok := Button(word)
		if !ok {
			if len(words) == 1 {
				return parseMask(text, word)
			}
			if slices.Contains(releaseNames, word) {
				return 0, fmt.Errorf("%q cannot be combined with other names", word)
			}

			return 0, fmt.Errorf("unknown button %q, use %s", word, strings.Join(Choices(), ", "))
		}
		mask |= button
	}

	return mask, nil
}

// parseMask reads a hexadecimal byte of one or two digits with an optional 0x or $ prefix.
// The error message shows the complete text of the user.
func parseMask(text, word string) (byte, error) {
	digits, found := strings.CutPrefix(word, "0x")
	if !found {
		digits = strings.TrimPrefix(word, "$")
	}

	value, err := strconv.ParseUint(digits, 16, 8)
	if err != nil || len(digits) > 2 {
		return 0, fmt.Errorf("unknown button %q, use %s or a hex mask such as 81",
			text, strings.Join(Choices(), ", "))
	}

	return byte(value), nil
}
