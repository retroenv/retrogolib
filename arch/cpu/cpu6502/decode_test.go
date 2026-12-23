package cpu6502

import (
	"errors"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestDecode(t *testing.T) {
	data := []byte{0xad, 0x34, 0x12}
	for n := range data {
		_, ok := Decode(0, data[:n])
		assert.False(t, ok)
	}
	ins, ok := Decode(0xffff, data)
	assert.True(t, ok)
	assert.Equal(t, Absolute(0x1234), ins.Operand())
	assert.Equal(t, uint16(2), ins.Following())
}

func TestBranch(t *testing.T) {
	for _, tc := range []struct{ clear, set, mask byte }{
		{0x10, 0x30, 0x80}, {0x50, 0x70, 0x40}, {0x90, 0xb0, 1}, {0xd0, 0xf0, 2},
	} {
		for _, op := range []byte{tc.clear, tc.set} {
			ins, ok := Decode(0, []byte{op, 0xfd})
			assert.True(t, ok)
			assert.Equal(t, uint16(0xffff), ins.Relative())
			assert.Equal(t, op == tc.set, ins.Taken(tc.mask))
			assert.Equal(t, op == tc.clear, ins.Taken(^tc.mask))
		}
	}
}

func TestWriteValue(t *testing.T) {
	for _, tc := range []struct{ op, value, want byte }{
		{0x26, 0x80, 1}, {0x66, 1, 0x80}, {0xe6, 0xff, 0}, {0xc6, 0, 0xff},
	} {
		ins, ok := Decode(0, []byte{tc.op, 0})
		assert.True(t, ok)
		result, valid := ins.WriteValue(Registers{P: 1}, tc.value)
		assert.True(t, valid)
		assert.Equal(t, tc.want, result)
	}
}

func TestDecodeOperandReads(t *testing.T) {
	for b, op := range Opcodes {
		data := []byte{byte(b), 0x80, 0x40}
		ins, ok := Decode(0xffff, data)
		assert.True(t, ok)
		reads := 0
		operand, raw, err := op.Addressing.ReadOperand(ins.Address, func(address uint16) (byte, error) {
			assert.Equal(t, uint16(reads), address)
			reads++
			return data[reads], nil
		})
		assert.NoError(t, err)
		assert.Equal(t, op.Size()-1, reads)
		assert.Equal(t, ins.Operand(), operand)
		assert.Equal(t, string(data[1:op.Size()]), string(raw))
		assert.Equal(t, op.ReadsMemory(MemoryReadInstructions), op.Access() == ReadAccess)
		assert.Equal(t, op.WritesMemory(MemoryWriteInstructions), op.Access() == WriteAccess)
		assert.Equal(t, op.ReadWritesMemory(MemoryReadWriteInstructions), op.Access() == ReadWriteAccess)
	}
}

func TestOperandReadFailure(t *testing.T) {
	failure := errors.New("read failed")
	_, _, err := AbsoluteAddressing.ReadOperand(0x8000, func(addr uint16) (byte, error) {
		if addr == 0x8002 {
			return 0, failure
		}
		return 1, nil
	})
	assert.ErrorIs(t, err, failure)
	assert.ErrorContains(t, err, "8002")
}

func TestOperandValue(t *testing.T) {
	for _, tc := range []struct {
		opcode  byte
		value   uint16
		valid   bool
		data    bool
		indexed bool
	}{
		{opcode: 0xa9, value: 0x34, valid: true},                              // LDA #$34
		{opcode: 0xa5, value: 0x34, valid: true},                              // LDA $34
		{opcode: 0xb5, value: 0x34, valid: true, indexed: true},               // LDA $34,X
		{opcode: 0xb6, value: 0x34, valid: true, indexed: true},               // LDX $34,Y
		{opcode: 0xad, value: 0x1234, valid: true, data: true},                // LDA $1234
		{opcode: 0xbd, value: 0x1234, valid: true, data: true, indexed: true}, // LDA $1234,X
		{opcode: 0xb9, value: 0x1234, valid: true, data: true, indexed: true}, // LDA $1234,Y
		{opcode: 0xa1, value: 0x34, valid: true, indexed: true},               // LDA ($34,X)
		{opcode: 0xb1, value: 0x34, valid: true, indexed: true},               // LDA ($34),Y
		{opcode: 0x6c, value: 0x1234, valid: true},                            // JMP ($1234)
		{opcode: 0x4c, value: 0x1234, valid: true},                            // JMP $1234
		{opcode: 0x20, value: 0x1234, valid: true},                            // JSR $1234
		{opcode: 0xd0, value: 0x8036, valid: true},                            // BNE $8036
		{opcode: 0x0a}, // ASL A
		{opcode: 0xea}, // NOP
	} {
		ins, ok := Decode(0x8000, []byte{tc.opcode, 0x34, 0x12})
		assert.True(t, ok)

		value, ok := ins.OperandValue()
		assert.Equal(t, tc.valid, ok)
		assert.Equal(t, tc.value, value)
		assert.Equal(t, tc.indexed, ins.Op.Addressing.Indexed())

		address, ok := ins.AbsoluteDataAddress()
		assert.Equal(t, tc.data, ok)
		if tc.data {
			assert.Equal(t, tc.value, address)
		}
	}
}

func TestComplementaryBranch(t *testing.T) {
	for _, op := range Opcodes {
		if op.Addressing != RelativeAddressing {
			continue
		}
		name := op.Instruction.Name
		other, ok := ComplementaryBranch(name)
		assert.True(t, ok)
		assert.NotEqual(t, name, other)

		// The opcodes of complementary branches differ only in bit 5.
		code := Instructions[name].Addressing[RelativeAddressing].Opcode
		assert.Equal(t, code^0x20, Instructions[other].Addressing[RelativeAddressing].Opcode)
	}

	_, ok := ComplementaryBranch(JmpName)
	assert.False(t, ok)
}
