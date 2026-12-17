package cpu6502

import (
	"fmt"
)

type paramReaderFunc func(c *CPU) ([]any, []byte, bool)

var paramReader = map[AddressingMode]paramReaderFunc{
	ImpliedAddressing:           paramReaderImplied,
	ImmediateAddressing:         paramReaderImmediate,
	AccumulatorAddressing:       paramReaderAccumulator,
	AbsoluteAddressing:          paramReaderAbsolute,
	AbsoluteXAddressing:         paramReaderAbsoluteX,
	AbsoluteYAddressing:         paramReaderAbsoluteY,
	ZeroPageAddressing:          paramReaderZeroPage,
	ZeroPageXAddressing:         paramReaderZeroPageX,
	ZeroPageYAddressing:         paramReaderZeroPageY,
	RelativeAddressing:          paramReaderRelative,
	IndirectAddressing:          paramReaderIndirect,
	IndirectXAddressing:         paramReaderIndirectX,
	IndirectYAddressing:         paramReaderIndirectY,
	ZeroPageIndirectAddressing:  paramReaderZeroPageIndirect,
	AbsoluteXIndirectAddressing: paramReaderAbsoluteXIndirect,
	ZeroPageRelativeAddressing:  paramReaderZeroPageRelative,
}

// readOpParams reads the opcode parameters after the first opcode byte
// and translates it into emulator specific types.
func readOpParams(c *CPU, addressing AddressingMode) ([]any, []byte, bool, error) {
	fun, ok := paramReader[addressing]
	if !ok {
		return nil, nil, false, fmt.Errorf("%w: mode 0x%02x", ErrUnsupportedAddressingMode, addressing)
	}

	params, opcodes, pageCrossed := fun(c)

	return params, opcodes, pageCrossed, nil
}

func paramReaderImplied(_ *CPU) ([]any, []byte, bool) {
	return nil, nil, false
}

func paramReaderImmediate(c *CPU) ([]any, []byte, bool) {
	b := c.memory.Read(c.PC + 1)
	params := []any{int(b)}
	opcodes := []byte{b}

	return params, opcodes, false
}

func paramReaderAccumulator(_ *CPU) ([]any, []byte, bool) {
	params := []any{Accumulator(0)}
	return params, nil, false
}

func paramReaderAbsolute(c *CPU) ([]any, []byte, bool) {
	b1 := uint16(c.memory.Read(c.PC + 1))
	b2 := uint16(c.memory.Read(c.PC + 2))

	params := []any{Absolute(b2<<8 | b1)}
	opcodes := []byte{byte(b1), byte(b2)}

	return params, opcodes, false
}

func paramReaderAbsoluteX(c *CPU) ([]any, []byte, bool) {
	b1 := uint16(c.memory.Read(c.PC + 1))
	b2 := uint16(c.memory.Read(c.PC + 2))
	w := b2<<8 | b1
	_, pageCrossed := offsetAddress(w, c.X)

	params := []any{Absolute(w), &c.X}
	opcodes := []byte{byte(b1), byte(b2)}

	return params, opcodes, pageCrossed
}

func paramReaderAbsoluteY(c *CPU) ([]any, []byte, bool) {
	b1 := uint16(c.memory.Read(c.PC + 1))
	b2 := uint16(c.memory.Read(c.PC + 2))
	w := b2<<8 | b1
	_, pageCrossed := offsetAddress(w, c.Y)

	params := []any{Absolute(w), &c.Y}
	opcodes := []byte{byte(b1), byte(b2)}

	return params, opcodes, pageCrossed
}

func paramReaderZeroPage(c *CPU) ([]any, []byte, bool) {
	b := c.memory.Read(c.PC + 1)

	params := []any{Absolute(b)}
	opcodes := []byte{b}

	return params, opcodes, false
}

func paramReaderZeroPageX(c *CPU) ([]any, []byte, bool) {
	b := c.memory.Read(c.PC + 1)

	params := []any{ZeroPage(b), &c.X}
	opcodes := []byte{b}

	return params, opcodes, false
}

func paramReaderZeroPageY(c *CPU) ([]any, []byte, bool) {
	b := c.memory.Read(c.PC + 1)

	params := []any{ZeroPage(b), &c.Y}
	opcodes := []byte{b}

	return params, opcodes, false
}

func paramReaderRelative(c *CPU) ([]any, []byte, bool) {
	offset := uint16(c.memory.Read(c.PC + 1))

	var address uint16
	if offset < 0x80 {
		address = c.PC + 2 + offset
	} else {
		address = c.PC + 2 + offset - 0x100
	}

	params := []any{Absolute(address)}
	opcodes := []byte{byte(offset)}

	return params, opcodes, false
}

func paramReaderIndirect(c *CPU) ([]any, []byte, bool) {
	// Read the pointer address from the instruction stream sequentially (no page-wrap bug here).
	// The NMOS page-wrap bug only applies when reading the jump target FROM the pointer address,
	// which is handled in jmp() via ReadWordBug.
	b1 := c.memory.Read(c.PC + 1)
	b2 := c.memory.Read(c.PC + 2)
	address := uint16(b1) | uint16(b2)<<8

	params := []any{Indirect(address)}
	opcodes := []byte{b1, b2}

	return params, opcodes, false
}

func paramReaderIndirectX(c *CPU) ([]any, []byte, bool) {
	b := c.memory.Read(c.PC + 1)
	offset := uint16(b + c.X)

	address := c.memory.ReadWordBug(offset)
	params := []any{IndirectResolved(address), &c.X}

	opcodes := []byte{b}

	return params, opcodes, false
}

func paramReaderIndirectY(c *CPU) ([]any, []byte, bool) {
	b := c.memory.Read(c.PC + 1)

	var pageCrossed bool

	address := c.memory.ReadWordBug(uint16(b))
	address, pageCrossed = offsetAddress(address, c.Y)
	params := []any{IndirectResolved(address), &c.Y}

	opcodes := []byte{b}

	return params, opcodes, pageCrossed
}

// paramReaderZeroPageIndirect reads the zero page indirect addressing mode (zp).
// Reads a zero-page address byte, then reads the 16-bit pointer at that zero-page location.
// Uses ReadWordBug to wrap within the zero page (e.g., zp=0xFF reads lo from 0xFF, hi from 0x00).
func paramReaderZeroPageIndirect(c *CPU) ([]any, []byte, bool) {
	b := c.memory.Read(c.PC + 1)
	address := c.memory.ReadWordBug(uint16(b))
	params := []any{ZeroPageIndirect(b), IndirectResolved(address)}
	opcodes := []byte{b}

	return params, opcodes, false
}

// paramReaderAbsoluteXIndirect reads the absolute indexed indirect addressing mode (abs,X).
// Used by 65C02 JMP (abs,X): reads abs+X as a 16-bit pointer.
func paramReaderAbsoluteXIndirect(c *CPU) ([]any, []byte, bool) {
	b1 := uint16(c.memory.Read(c.PC + 1))
	b2 := uint16(c.memory.Read(c.PC + 2))
	base := b2<<8 | b1
	address := c.memory.ReadWord(base + uint16(c.X))
	params := []any{AbsoluteXIndirect(base), Absolute(address)}
	opcodes := []byte{byte(b1), byte(b2)}

	return params, opcodes, false
}

// paramReaderZeroPageRelative reads the zero-page + relative addressing mode.
// Used by 65C02 Rockwell BBR/BBS instructions: opcode zp rel (3 bytes total).
// Returns the zero-page address (to test a bit) and the branch target address.
func paramReaderZeroPageRelative(c *CPU) ([]any, []byte, bool) {
	zp := c.memory.Read(c.PC + 1)
	rel := c.memory.Read(c.PC + 2)

	var target uint16
	if rel < 0x80 {
		target = c.PC + 3 + uint16(rel)
	} else {
		target = c.PC + 3 + uint16(rel) - 0x100
	}

	params := []any{ZeroPage(zp), Absolute(target)}
	opcodes := []byte{zp, rel}

	return params, opcodes, false
}

// offsetAddress returns the offset address and whether it crosses a page boundary.
func offsetAddress(address uint16, offset byte) (uint16, bool) {
	newAddress := address + uint16(offset)
	pageCrossed := newAddress&0xff00 != address&0xff00
	return newAddress, pageCrossed
}

// hasAccumulatorParam returns whether the passed or missing parameter
// indicates usage of the accumulator register.
func hasAccumulatorParam(params ...any) bool {
	if len(params) == 0 {
		return true
	}
	_, ok := params[0].(Accumulator)

	return ok
}

// operand returns the parameter at index as type T. It returns
// ErrMissingParameter if params has no parameter at index, and
// ErrInvalidParameterType if the parameter has a different type. All
// instruction handlers read their parameters with it, because ParamFunc is an
// exported field that a caller can call with any parameters.
func operand[T any](params []any, index int) (T, error) {
	var zero T
	if index >= len(params) {
		return zero, fmt.Errorf("%w: parameter %d", ErrMissingParameter, index)
	}

	value, ok := params[index].(T)
	if !ok {
		return zero, fmt.Errorf("%w: parameter %d has type %T", ErrInvalidParameterType, index, params[index])
	}

	return value, nil
}
