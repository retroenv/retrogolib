package cpu6502

// ReadWord reads a low byte and a high byte from the specified addresses.
// The caller can reject an access before it reads either byte.
type ReadWord func(low, high uint16) (uint16, bool)

// DirectTarget returns a relative branch target or the address of a direct JMP or JSR.
// It does not evaluate the branch condition.
func (ins Decoded) DirectTarget() (uint16, bool) {
	if ins.Op.Addressing == RelativeAddressing {
		return ins.Relative(), true
	}
	if ins.Op.Addressing == AbsoluteAddressing && (ins.Op.Instruction == JmpInst || ins.Op.Instruction == JsrInst) {
		return ins.Word(), true
	}
	return 0, false
}

// NextPC predicts the next instruction on an NMOS 6502. BRK, KIL and
// unavailable pointer or stack bytes have no predicted address.
func (ins Decoded) NextPC(regs Registers, read ReadWord) (uint16, bool) {
	if target, ok := ins.DirectTarget(); ok {
		if ins.Op.Addressing == RelativeAddressing && !ins.Taken(regs.P) {
			return ins.Following(), true
		}
		return target, true
	}

	switch ins.Op.Instruction {
	case BrkInst, KilInst, nil:
		return 0, false
	case JmpInst:
		return read.wrapped(ins.Word())

	case RtsInst, RtiInst:
		offset := regs.SP + 1
		if ins.Op.Instruction == RtiInst {
			offset++
		}

		target, ok := read.wrapped(StackBase + uint16(offset))
		if ok && ins.Op.Instruction == RtsInst {
			target++
		}

		return target, ok

	default:
		return ins.Following(), true
	}
}

// StackPointerAfter returns the stack pointer before byte truncation.
// The result lets a debugger detect wrap in either direction.
func (ins Decoded) StackPointerAfter(regs Registers) int {
	pointer := int(regs.SP)
	switch ins.Op.Instruction {
	case TxsInst:
		return int(regs.X)
	case PhaInst, PhpInst:
		return pointer - 1
	case JsrInst:
		return pointer - 2
	case BrkInst:
		return pointer - 3
	case PlaInst, PlpInst:
		return pointer + 1
	case RtsInst:
		return pointer + 2
	case RtiInst:
		return pointer + 3
	default:
		return pointer
	}
}

func (read ReadWord) wrapped(address uint16) (uint16, bool) {
	if read == nil {
		return 0, false
	}
	return read(address, NextInPage(address))
}

// NextInPage increments the low byte without a carry into the high byte.
// The NMOS 6502 uses this rule for indirect JMP and zero-page pointers.
func NextInPage(address uint16) uint16 {
	return address&0xff00 | uint16(byte(address)+1)
}
