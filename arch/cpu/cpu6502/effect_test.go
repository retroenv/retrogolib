package cpu6502

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestEffect(t *testing.T) {
	regs := Registers{
		A: 0x0f,
		X: 0x10,
		Y: 0x20,
	}
	for _, tc := range []struct {
		opcode, value byte
		want          string
	}{
		{0x29, 0x3c, "$0F & $3C = $0C"},
		{0x09, 0x30, "$0F | $30 = $3F"},
		{0x49, 0xff, "$0F ^ $FF = $F0"},
		{0xc9, 0x10, "A $0F < $10"},
		{0xe0, 0x10, "X $10 = $10"},
		{0xc0, 0x10, "Y $20 > $10"},
		{0xa9, 0x10, ""},
	} {
		ins, ok := Decode(0, []byte{tc.opcode, tc.value})
		assert.True(t, ok)
		assert.Equal(t, tc.want, ins.Effect(regs, tc.value))
	}
}

// TestWriteValueMatchesEmulation compares the value and address of each stable
// store and read-modify-write opcode with the CPU emulation.
func TestWriteValueMatchesEmulation(t *testing.T) {
	const operand = 0x9a

	for code, op := range Opcodes {
		access := op.Access()
		if access != WriteAccess && access != ReadWriteAccess {
			continue
		}

		t.Run(op.Instruction.Name, func(t *testing.T) {
			memory, err := NewMemory(&testMemory{})
			assert.NoError(t, err)
			cpu := newTestCPU(t, memory)

			cpu.PC = 0x8000
			cpu.A = 0xd3
			cpu.X = 0x71
			cpu.Y = 0x35
			cpu.Flags.C = 1
			regs := Registers{
				A:  cpu.A,
				X:  cpu.X,
				Y:  cpu.Y,
				P:  cpu.GetFlags(),
				SP: cpu.SP,
			}

			data := []byte{byte(code), 0x40, 0x12}
			for index, value := range data {
				memory.Write(cpu.PC+uint16(index), value)
			}
			memory.WriteWord(0x40, 0x3000)
			memory.WriteWord(0x40+uint16(cpu.X), 0x4000)

			ins, ok := Decode(cpu.PC, data)
			assert.True(t, ok)
			address, ok := ins.EffectiveAddress(regs, func(low, high uint16) (uint16, bool) {
				return uint16(memory.Read(low)) | uint16(memory.Read(high))<<8, true
			})
			assert.True(t, ok)

			value, ok := ins.WriteValue(regs, operand)
			switch op.Instruction {
			case ShaInst, ShxInst, ShyInst, TasInst:
				assert.False(t, ok)
				return
			}
			assert.True(t, ok)

			memory.Write(address, operand)
			assert.NoError(t, cpu.Step())
			assert.Equal(t, memory.Read(address), value)
		})
	}
}
