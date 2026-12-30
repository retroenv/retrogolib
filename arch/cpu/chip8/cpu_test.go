package chip8

import (
	"encoding/json"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestStateSerializesKeyWait(t *testing.T) {
	t.Parallel()

	c := New()
	c.keyWait = KeyWait{
		Active:   true,
		Pressed:  true,
		Key:      5,
		Register: 2,
	}
	c.drewThisFrame = true

	// External save states serialize the exported fields only.
	data, err := json.Marshal(c.State())
	assert.NoError(t, err)
	var state State
	assert.NoError(t, json.Unmarshal(data, &state))

	restored := New()
	restored.SetState(state)
	assert.Equal(t, c.keyWait, restored.keyWait)
	assert.True(t, restored.drewThisFrame)

	// The restored wait completes on the key release.
	restored.Key[5] = false
	assert.NoError(t, execute(restored, 0xF00A)) // LD V0, K
	assert.Equal(t, uint8(5), restored.V[2])
	assert.Equal(t, uint16(0x202), restored.PC)
	assert.Equal(t, KeyWait{}, restored.keyWait)
}

func TestLdVxKRejectsInvalidRestoredIndices(t *testing.T) {
	t.Parallel()

	c := New()
	c.keyWait = KeyWait{
		Active:   true,
		Register: 16,
	}
	assert.ErrorIs(t, execute(c, 0xF00A), ErrRegisterOutOfBounds)

	c = New()
	c.keyWait = KeyWait{
		Active:  true,
		Pressed: true,
		Key:     16,
	}
	assert.ErrorIs(t, execute(c, 0xF00A), ErrRegisterOutOfBounds)
}

func TestRetRejectsInvalidRestoredStackPointer(t *testing.T) {
	t.Parallel()

	c := New()
	state := c.State()
	state.SP = 18
	state.Memory[initialProgramCounter+1] = 0xEE // RET
	c.SetState(state)

	assert.ErrorIs(t, c.Step(), ErrStackOverflow)
}

// execute writes an opcode at the program counter and executes it with Step.
func execute(c *CPU, opcode uint16) error {
	c.Memory[c.PC] = byte(opcode >> 8)
	c.Memory[c.PC+1] = byte(opcode)

	return c.Step()
}
