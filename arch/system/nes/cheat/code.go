// Package cheat decodes NES Game Genie codes and hexadecimal cheat codes.
package cheat

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/retroenv/retrogolib/arch/system/nes"
)

// gameGenieLetters gives the letters in the order of their values, from 0 to 15. The conversion in
// parseGameGenie and these values come from https://tuxnes.sourceforge.net/gamegenie.html.
const gameGenieLetters = "APZLGITYEOXUKSVN"

// Code specifies a replacement byte for a CPU read from $8000 to $FFFF.
type Code struct {
	Address uint16
	Compare *byte // If nil, replace any byte. Otherwise, replace only a byte that matches this value.
	Value   byte
}

// String returns the cheat as ADDRESS:VALUE or ADDRESS:COMPARE:VALUE.
func (code Code) String() string {
	if code.Compare != nil {
		return fmt.Sprintf("%04X:%02X:%02X", code.Address, *code.Compare, code.Value)
	}

	return fmt.Sprintf("%04X:%02X", code.Address, code.Value)
}

// Parse reads a Game Genie code of six or eight letters or a hexadecimal
// code in ADDRESS:VALUE or ADDRESS:COMPARE:VALUE format.
// Letters can be uppercase or lowercase. A hexadecimal address can start with $.
func Parse(code string) (Code, error) {
	address, values, found := strings.Cut(code, ":")
	if !found {
		return parseGameGenie(code)
	}

	return parseRaw(strings.TrimPrefix(address, "$"), values)
}

func parseRaw(addressText, values string) (Code, error) {
	first, second, hasCompare := strings.Cut(values, ":")
	if strings.Contains(second, ":") {
		return Code{}, errors.New("use ADDRESS:VALUE or ADDRESS:COMPARE:VALUE")
	}

	address, err := strconv.ParseUint(addressText, 16, 16)
	if err != nil || address < nes.CodeBaseAddress {
		return Code{}, errors.New("the address must be a hexadecimal number from 8000 to FFFF")
	}

	value, err := parseHexByte(first)
	if err != nil {
		return Code{}, err
	}

	var compare *byte

	if hasCompare {
		compare = new(value)
		value, err = parseHexByte(second)
		if err != nil {
			return Code{}, err
		}
	}

	return Code{
		Address: uint16(address),
		Compare: compare,
		Value:   value,
	}, nil
}

func parseHexByte(text string) (byte, error) {
	value, err := strconv.ParseUint(text, 16, 8)
	if err != nil {
		return 0, errors.New("each value must be a hexadecimal number from 00 to FF")
	}

	return byte(value), nil
}

// parseGameGenie uses the code length to identify codes with a compare byte.
// It ignores the high bit of the third letter. See https://www.nesdev.org/wiki/Game_Genie.
func parseGameGenie(code string) (Code, error) {
	const (
		shortLength   = 6
		compareLength = 8
		lowBits       = 0x07
	)

	// Change the case before the length check, because this can change the number of bytes.
	code = strings.ToUpper(code)
	if len(code) != shortLength && len(code) != compareLength {
		return Code{}, errors.New("a Game Genie code has six or eight letters")
	}

	letters := make([]byte, len(code))

	for index, letter := range code {
		value := strings.IndexRune(gameGenieLetters, letter)
		if value < 0 {
			return Code{}, fmt.Errorf("a Game Genie code contains only the letters %s", gameGenieLetters)
		}

		letters[index] = byte(value)
	}

	// Each nibble gets bits 0 to 2 from one letter and bit 3 from another.
	nibble := func(low, high int) byte {
		return letters[low]&lowBits | letters[high]&0x08
	}

	address := nes.CodeBaseAddress | uint16(letters[3]&lowBits)<<12 |
		uint16(nibble(5, 4))<<8 | uint16(nibble(2, 1))<<4 | uint16(nibble(4, 3))

	last := len(letters) - 1
	result := Code{
		Address: address,
		Value:   nibble(1, 0)<<4 | nibble(0, last),
	}

	if len(letters) == compareLength {
		result.Compare = new(nibble(7, 6)<<4 | nibble(6, 5))
	}

	return result, nil
}
