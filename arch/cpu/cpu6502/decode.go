package cpu6502

import "encoding/binary"

var complementaryBranches = map[string]string{
	BeqName: BneName, // Zero flag: equal vs not equal
	BneName: BeqName,
	BccName: BcsName, // Carry flag: clear vs set
	BcsName: BccName,
	BplName: BmiName, // Negative flag: plus vs minus
	BmiName: BplName,
	BvcName: BvsName, // Overflow flag: clear vs set
	BvsName: BvcName,
}

// Decoded holds an instruction and its address.
type Decoded struct {
	Address uint16
	Data    [MaxOpcodeSize]byte
	Op      Opcode
}

// Word reads a two-byte operand.
func (ins Decoded) Word() uint16 {
	return binary.LittleEndian.Uint16(ins.Data[1:])
}

// Following returns the address after the instruction.
func (ins Decoded) Following() uint16 {
	return ins.Address + uint16(ins.Op.Size())
}

// Relative returns the target of a relative branch.
func (ins Decoded) Relative() uint16 {
	return RelativeTarget(ins.Following(), ins.Data[1])
}

// BranchFlag returns the flag name and value for a relative branch.
func (ins Decoded) BranchFlag(status byte) (byte, byte) {
	// Bits 7 and 6 select N, V, C or Z.
	index := ins.Data[0] >> 6
	shift := [4]byte{7, 6, 0, 1}

	return "NVCZ"[index], status >> shift[index] & 1
}

// Taken reports whether a relative branch will occur.
func (ins Decoded) Taken(status byte) bool {
	_, value := ins.BranchFlag(status)

	return value == ins.Data[0]>>5&1
}

// Operand returns the typed operand without reading the target address.
func (ins Decoded) Operand() any {
	return ins.Op.Addressing.operand(ins.Address, ins.Data[1:])
}

// OperandValue returns the numeric operand. For a branch it returns the target.
func (ins Decoded) OperandValue() (uint16, bool) {
	if ins.Op.Addressing == ImmediateAddressing {
		return uint16(ins.Data[1]), true
	}
	return OperandAddress(ins.Operand())
}

// Indexed reports whether the mode uses X or Y.
func (mode AddressingMode) Indexed() bool {
	switch mode {
	case ZeroPageXAddressing, ZeroPageYAddressing,
		AbsoluteXAddressing, AbsoluteYAddressing,
		IndirectXAddressing, IndirectYAddressing, AbsoluteXIndirectAddressing:
		return true
	default:
		return false
	}
}

// Access reports the type of access to the memory operand.
func (opcode Opcode) Access() AccessMode {
	switch {
	case opcode.ReadWritesMemory(MemoryReadWriteInstructions):
		return ReadWriteAccess
	case opcode.ReadsMemory(MemoryReadInstructions):
		return ReadAccess
	case opcode.WritesMemory(MemoryWriteInstructions):
		return WriteAccess
	default:
		return NoAccess
	}
}

// Decode reads one instruction. It returns false for incomplete input.
func Decode(address uint16, data []byte) (Decoded, bool) {
	if len(data) == 0 {
		return Decoded{}, false
	}
	op := Opcodes[data[0]]
	if op.Instruction == nil || len(data) < op.Size() {
		return Decoded{}, false
	}
	ins := Decoded{
		Address: address,
		Op:      op,
	}
	copy(ins.Data[:], data[:op.Size()])

	return ins, true
}

// RelativeTarget applies a signed displacement to the address after the instruction.
func RelativeTarget(next uint16, displacement byte) uint16 {
	return next + uint16(int8(displacement))
}

// ComplementaryBranch returns the mnemonic that tests the opposite flag value.
func ComplementaryBranch(name string) (string, bool) {
	other, ok := complementaryBranches[name]
	return other, ok
}

// OperandAddress returns the encoded address or the target of a relative branch.
// It does not apply an index or dereference a pointer.
func OperandAddress(param any) (uint16, bool) {
	switch val := param.(type) {
	case Absolute:
		return uint16(val), true
	case AbsoluteX:
		return uint16(val), true
	case AbsoluteY:
		return uint16(val), true
	case Indirect:
		return uint16(val), true
	case IndirectX:
		return uint16(val), true
	case IndirectY:
		return uint16(val), true
	case ZeroPage:
		return uint16(val), true
	case ZeroPageX:
		return uint16(val), true
	case ZeroPageY:
		return uint16(val), true
	default:
		return 0, false
	}
}
