package chip8

import (
	"sync"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

// TestSetKeyWhileStepping sets keys in one goroutine while another goroutine
// executes SKP. The race detector finds an access without the lock.
func TestSetKeyWhileStepping(t *testing.T) {
	c := New()
	// Both results of SKP continue at a jump to the start. The program must not
	// need a Reset, because Reset clears the program memory.
	copy(c.Memory[initialProgramCounter:], []byte{
		0xE0, 0x9E, // 0x200: SKP V0
		0x12, 0x00, // 0x202: JP 0x200
		0x12, 0x00, // 0x204: JP 0x200
	})

	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 1000 {
			assert.NoError(t, c.SetKey(0, i%2 == 0))
		}
	})

	for range 1000 {
		assert.NoError(t, c.Step()) // SKP V0
		assert.NoError(t, c.Step()) // JP 0x200
		assert.Equal(t, uint16(0x200), c.State().PC)
	}
	wg.Wait()

	assert.NoError(t, c.SetKey(0xF, true))
	assert.True(t, c.State().Key[0xF])
	assert.ErrorIs(t, c.SetKey(0x10, true), ErrKeyIndexOutOfBounds)
}

// TestSkipKeyInstructionsUseRegisterAddressing checks that SKP Vx and SKNP Vx
// have a register operand and no byte operand.
func TestSkipKeyInstructionsUseRegisterAddressing(t *testing.T) {
	for _, ins := range []*Instruction{SkpInst, SknpInst} {
		assert.Len(t, ins.Addressing, 1, ins.Name)
		_, ok := ins.Addressing[RegisterAddressing]
		assert.True(t, ok, ins.Name)
	}
}

// TestStepReturnsErrUnknownOpcode checks the sentinel error of an opcode that
// no instruction matches.
func TestStepReturnsErrUnknownOpcode(t *testing.T) {
	for _, word := range []uint16{0xE000, 0x5001, 0xF0FF} {
		assert.ErrorIs(t, execute(New(), word), ErrUnknownOpcode)
	}
}
