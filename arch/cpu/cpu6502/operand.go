package cpu6502

import (
	"encoding/binary"
	"fmt"
)

// AbsoluteDataAddress returns the base address of an absolute data operand.
// It excludes control transfers and does not add the index.
func (ins Decoded) AbsoluteDataAddress() (uint16, bool) {
	switch ins.Op.Addressing {
	case AbsoluteAddressing, AbsoluteXAddressing, AbsoluteYAddressing:
		if ins.Op.Instruction != JmpInst && ins.Op.Instruction != JsrInst {
			return ins.Word(), true
		}
	}

	return 0, false
}

// EffectiveAddress resolves a data operand. Only indexed indirect modes
// require a reader. A nil reader leaves those operands unresolved.
func (ins Decoded) EffectiveAddress(regs Registers, read ReadWord) (uint16, bool) {
	low := ins.Data[1]
	switch ins.Op.Addressing {
	case ZeroPageAddressing:
		return uint16(low), true
	case ZeroPageXAddressing:
		return zeroPageOffset(low, regs.X), true
	case ZeroPageYAddressing:
		return zeroPageOffset(low, regs.Y), true

	case AbsoluteXAddressing:
		address, _ := offsetAddress(ins.Word(), regs.X)

		return address, true

	case AbsoluteYAddressing:
		address, _ := offsetAddress(ins.Word(), regs.Y)

		return address, true

	case IndirectXAddressing:
		return read.wrapped(zeroPageOffset(low, regs.X))

	case IndirectYAddressing:
		base, ok := read.wrapped(uint16(low))
		if !ok {
			return 0, false
		}
		address, _ := offsetAddress(base, regs.Y)

		return address, true

	default:
		return ins.AbsoluteDataAddress()
	}
}

// ReadOperand reads only the operand bytes of an NMOS 6502 instruction.
// The address identifies the opcode. The caller supplies the memory map.
func (mode AddressingMode) ReadOperand(address uint16, read func(uint16) (byte, error)) (any, []byte, error) {
	if mode <= 0 || mode > RelativeAddressing || mode&(mode-1) != 0 {
		return nil, nil, fmt.Errorf("unsupported addressing mode %x", mode)
	}
	size := addressingModeSize(mode) - 1
	if size == 0 {
		return mode.operand(address, nil), nil, nil
	}
	data := make([]byte, size)
	for i := range data {
		addr := address + 1 + uint16(i)
		value, err := read(addr)
		if err != nil {
			return nil, nil, fmt.Errorf("reading memory at address %04x: %w", addr, err)
		}
		data[i] = value
	}

	return mode.operand(address, data), data, nil
}

func (mode AddressingMode) operand(address uint16, data []byte) any {
	switch mode {
	case ImpliedAddressing:
		return nil
	case AccumulatorAddressing:
		return Accumulator(0)
	case ImmediateAddressing:
		return int(data[0])
	case AbsoluteAddressing:
		return Absolute(binary.LittleEndian.Uint16(data))
	case AbsoluteXAddressing:
		return AbsoluteX(binary.LittleEndian.Uint16(data))
	case AbsoluteYAddressing:
		return AbsoluteY(binary.LittleEndian.Uint16(data))
	case ZeroPageAddressing:
		return ZeroPage(data[0])
	case ZeroPageXAddressing:
		return ZeroPageX(data[0])
	case ZeroPageYAddressing:
		return ZeroPageY(data[0])
	case RelativeAddressing:
		return Absolute(RelativeTarget(address+2, data[0]))
	case IndirectAddressing:
		return Indirect(binary.LittleEndian.Uint16(data))
	case IndirectXAddressing:
		return IndirectX(data[0])
	case IndirectYAddressing:
		return IndirectY(data[0])
	default:
		return nil
	}
}

func zeroPageOffset(base, index byte) uint16 {
	return uint16(base + index)
}
