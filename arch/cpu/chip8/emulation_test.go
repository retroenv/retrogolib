package chip8

import (
	"reflect"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestCls(t *testing.T) {
	c := New()
	c.Display[0] = 1
	c.Display[displayWidth+1] = 1
	c.Display[len(c.Display)-1] = 1
	assert.NoError(t, execute(c, 0x00E0)) // CLS

	for i := range c.Display {
		assert.Equal(t, 0, c.Display[i], "Display[%d] is not 0", i)
	}
	assert.True(t, c.RedrawScreen)
}

func TestRet(t *testing.T) {
	c := New()
	c.Stack[0] = 0x302 // Stack contains return address (after CALL instruction)
	c.SP = 1
	assert.NoError(t, execute(c, 0x00EE)) // RET
	assert.Equal(t, uint16(0x302), c.PC)  // PC restored to return address
	assert.Equal(t, uint8(0), c.SP)
}

func TestCallReturnInteraction(t *testing.T) {
	c := New()

	// Simulate CALL from address 0x200
	c.PC = 0x200
	assert.NoError(t, execute(c, 0x2300)) // CALL 0x300
	assert.Equal(t, uint16(0x300), c.PC)
	assert.Equal(t, uint16(0x202), c.Stack[0]) // Return address saved
	assert.Equal(t, uint8(1), c.SP)

	// Simulate RET
	assert.NoError(t, execute(c, 0x00EE))
	assert.Equal(t, uint16(0x202), c.PC) // Back to instruction after CALL
	assert.Equal(t, uint8(0), c.SP)
}

func TestJp(t *testing.T) {
	c := New()
	assert.NoError(t, execute(c, 0x1123)) // JP 0x123
	assert.Equal(t, uint16(0x123), c.PC)
}

func TestCall(t *testing.T) {
	c := New()
	c.PC = 0x200
	assert.NoError(t, execute(c, 0x2123)) // CALL 0x123
	assert.Equal(t, uint16(0x123), c.PC)
	assert.Equal(t, uint16(0x202), c.Stack[0]) // Should save return address (PC+2)
	assert.Equal(t, uint8(1), c.SP)
}

func TestSe(t *testing.T) {
	c := New()
	c.V[0] = 0x12
	assert.NoError(t, execute(c, 0x3012)) // SE V0, 0x12 - should skip because V0 == 0x12
	assert.Equal(t, uint16(0x204), c.PC)  // Should skip next instruction

	c.PC = 0x200
	assert.NoError(t, execute(c, 0x3013)) // SE V0, 0x13
	assert.Equal(t, uint16(0x202), c.PC)  // Should not skip
}

func TestSne(t *testing.T) {
	c := New()
	c.V[0] = 0x12
	assert.NoError(t, execute(c, 0x4012)) // SNE V0, 0x12
	assert.Equal(t, uint16(0x202), c.PC)  // Should not skip

	c.PC = 0x200
	assert.NoError(t, execute(c, 0x4013)) // SNE V0, 0x13
	assert.Equal(t, uint16(0x204), c.PC)  // Should skip next instruction
}

func TestOr(t *testing.T) {
	c := New()
	c.V[0] = 0x12
	c.V[1] = 0x34
	c.V[0xf] = 1
	assert.NoError(t, execute(c, 0x8011)) // OR V0, V1
	assert.Equal(t, uint8(0x36), c.V[0])
	assert.Equal(t, uint8(0), c.V[0xf])
}

func TestXor(t *testing.T) {
	c := New()
	c.V[0] = 0x12
	c.V[1] = 0x34
	c.V[0xf] = 1
	assert.NoError(t, execute(c, 0x8013)) // XOR V0, V1
	assert.Equal(t, uint8(0x26), c.V[0])
	assert.Equal(t, uint8(0), c.V[0xf])
}

func TestAdd(t *testing.T) {
	c := New()

	c.V[0] = 0x12
	assert.NoError(t, execute(c, 0x7034)) // ADD V0, 0x34
	assert.Equal(t, uint8(0x46), c.V[0])

	c.V[0] = 0x12
	c.V[1] = 0x34
	assert.NoError(t, execute(c, 0x8014)) // ADD V0, V1
	assert.Equal(t, uint8(0x46), c.V[0])
}

func TestSub(t *testing.T) {
	c := New()
	c.V[0] = 0x34
	c.V[1] = 0x12
	assert.NoError(t, execute(c, 0x8015)) // SUB V0, V1
	assert.Equal(t, uint8(0x22), c.V[0])
}

func TestLd(t *testing.T) {
	c := New()
	assert.NoError(t, execute(c, 0x6012)) // LD V0, 0x12
	assert.Equal(t, uint8(0x12), c.V[0])

	assert.NoError(t, execute(c, 0x8100)) // LD V1, V0
	assert.Equal(t, uint8(0x12), c.V[1])

	assert.NoError(t, execute(c, 0xA345)) // LD I, 0x345
	assert.Equal(t, uint16(0x345), c.I)
	assert.Equal(t, uint16(0x206), c.PC)
}

func TestAnd(t *testing.T) {
	c := New()
	c.V[0] = 0x12
	c.V[1] = 0x34
	c.V[0xf] = 1
	assert.NoError(t, execute(c, 0x8012)) // AND V0, V1
	assert.Equal(t, uint8(0x10), c.V[0])
	assert.Equal(t, uint8(0), c.V[0xf])
}

func TestDrw(t *testing.T) {
	c := New()
	c.Memory[0] = 0b11110000
	c.Memory[1] = 0b00001111
	c.Memory[2] = 0b11110000
	c.Memory[3] = 0b00001111
	c.Display[0] = 1
	c.Display[1] = 1
	c.Display[displayWidth] = 1
	c.Display[displayWidth+1] = 1
	assert.NoError(t, execute(c, 0xD003)) // DRW V0, V0, 3

	assert.Equal(t, uint8(1), c.V[0xF])
	assert.Equal(t, 0, c.Display[0])
	assert.Equal(t, 0, c.Display[1])
	assert.Equal(t, 1, c.Display[displayWidth])
	assert.Equal(t, 1, c.Display[displayWidth+1])
	assert.True(t, c.RedrawScreen)
}

func TestShl(t *testing.T) {
	c := New()
	c.V[0] = 0
	c.V[1] = 0b10000000

	assert.NoError(t, execute(c, 0x801E)) // SHL V0, V1
	assert.Equal(t, uint8(1), c.V[0xF])
	assert.Equal(t, uint8(0), c.V[0])

	c.V[1] = 1
	assert.NoError(t, execute(c, 0x801E)) // SHL V0, V1
	assert.Equal(t, uint8(0), c.V[0xF])
	assert.Equal(t, uint8(2), c.V[0])
}

func TestShr(t *testing.T) {
	c := New()
	c.V[0] = 0
	c.V[1] = 0b00000001

	assert.NoError(t, execute(c, 0x8016)) // SHR V0, V1
	assert.Equal(t, uint8(1), c.V[0xF])
	assert.Equal(t, uint8(0), c.V[0])

	c.V[1] = 4
	assert.NoError(t, execute(c, 0x8016)) // SHR V0, V1
	assert.Equal(t, uint8(0), c.V[0xF])
	assert.Equal(t, uint8(2), c.V[0])
}

func TestSkp(t *testing.T) {
	c := New()

	c.Key[0] = true
	assert.NoError(t, execute(c, 0xE09E)) // SKP V0
	assert.Equal(t, uint16(0x204), c.PC)

	c.Key[0] = false
	assert.NoError(t, execute(c, 0xE09E)) // SKP V0
	assert.Equal(t, uint16(0x206), c.PC)
}

func TestSknp(t *testing.T) {
	c := New()

	c.Key[0] = false
	assert.NoError(t, execute(c, 0xE0A1)) // SKNP V0
	assert.Equal(t, uint16(0x204), c.PC)

	c.Key[0] = true
	assert.NoError(t, execute(c, 0xE0A1)) // SKNP V0
	assert.Equal(t, uint16(0x206), c.PC)
}

func TestSubn(t *testing.T) {
	t.Parallel()
	c := New()

	// Test SUBN without borrow (Vy > Vx)
	c.V[0] = 0x12
	c.V[1] = 0x34
	assert.NoError(t, execute(c, 0x8017)) // SUBN V0, V1
	assert.Equal(t, uint8(0x22), c.V[0])
	assert.Equal(t, uint8(0x01), c.V[0xF], "No borrow flag should be set")

	// Test SUBN with borrow (Vy < Vx)
	c.V[0] = 0x34
	c.V[1] = 0x12
	assert.NoError(t, execute(c, 0x8017)) // SUBN V0, V1
	assert.Equal(t, uint8(0xDE), c.V[0])
	assert.Equal(t, uint8(0x00), c.V[0xF], "Borrow flag should be cleared")

	// Test SUBN with equal values (Vy == Vx, no borrow)
	c.V[0] = 0x42
	c.V[1] = 0x42
	assert.NoError(t, execute(c, 0x8017)) // SUBN V0, V1
	assert.Equal(t, uint8(0x00), c.V[0])
	assert.Equal(t, uint8(0x01), c.V[0xF], "No borrow flag should be set when equal")
}

func TestErrorConditions(t *testing.T) {
	c := New()

	// Test stack underflow
	c.SP = 0
	err := execute(c, 0x00EE) // RET
	assert.ErrorContains(t, err, "stack underflow")
	assert.ErrorIs(t, err, ErrStackUnderflow, "error should be ErrStackUnderflow")

	// Test stack overflow
	c.SP = 16
	err = execute(c, 0x2200) // CALL 0x200
	assert.ErrorContains(t, err, "stack overflow")
	assert.ErrorIs(t, err, ErrStackOverflow, "error should be ErrStackOverflow")

	// Test key index out of bounds
	c.V[0] = 16
	err = execute(c, 0xE09E) // SKP V0
	assert.ErrorContains(t, err, "key index out of bounds")
	assert.ErrorIs(t, err, ErrKeyIndexOutOfBounds, "error should be ErrKeyIndexOutOfBounds")

	err = execute(c, 0xE0A1) // SKNP V0
	assert.ErrorIs(t, err, ErrKeyIndexOutOfBounds, "error should be ErrKeyIndexOutOfBounds")

	// Test font index out of bounds
	c.V[0] = 16
	err = execute(c, 0xF029) // LD F, V0
	assert.ErrorContains(t, err, "font index out of bounds")
	assert.ErrorIs(t, err, ErrFontIndexOutOfBounds, "error should be ErrFontIndexOutOfBounds")
}

func TestMemoryBounds(t *testing.T) {
	c := New()

	// Test memory out of bounds in Step
	c.PC = 4095
	err := c.Step()
	assert.ErrorContains(t, err, "memory")
	assert.ErrorIs(t, err, ErrMemoryOutOfBounds, "error should be ErrMemoryOutOfBounds")
}

// TestIndexedMemoryBounds checks the instructions that access memory at I. The
// last address overflows 16 bits when the instruction adds its length.
func TestIndexedMemoryBounds(t *testing.T) {
	tests := []struct {
		name   string
		opcode uint16
		length uint16
	}{
		{name: "LD B, V0", opcode: 0xF033, length: 3},
		{name: "LD [I], V3", opcode: 0xF355, length: 4},
		{name: "LD V3, [I]", opcode: 0xF365, length: 4},
		{name: "DRW V0, V0, 5", opcode: 0xD005, length: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := New()
			lastValid := uint16(len(c.Memory)) - tt.length
			c.I = lastValid
			assert.NoError(t, execute(c, tt.opcode))
			assert.Equal(t, uint16(0x202), c.PC)

			for _, address := range []uint16{lastValid + 1, uint16(len(c.Memory)), 0xFFFF} {
				c = New()
				c.I = address
				assert.ErrorIs(t, execute(c, tt.opcode), ErrMemoryOutOfBounds, "I=0x%04X", address)
				assert.Equal(t, uint16(0x200), c.PC)
			}
		})
	}
}

// TestEmulationRejectsForeignOpcode checks that a handler with more than one
// opcode returns an error for an opcode of a different instruction.
func TestEmulationRejectsForeignOpcode(t *testing.T) {
	tests := []struct {
		instruction *Instruction
		opcode      uint16
	}{
		{instruction: AddInst, opcode: 0xF007}, // LD V0, DT
		{instruction: JpInst, opcode: 0x2300},  // CALL 0x300
		{instruction: LdInst, opcode: 0x7012},  // ADD V0, 0x12
		{instruction: LdInst, opcode: 0xF01E},  // ADD I, V0
		{instruction: SeInst, opcode: 0x4012},  // SNE V0, 0x12
		{instruction: SneInst, opcode: 0x3012}, // SE V0, 0x12
	}

	for _, tt := range tests {
		c := New()
		assert.Error(t, tt.instruction.Emulation(c, tt.opcode), "%s %04X", tt.instruction.Name, tt.opcode)
		assert.Equal(t, New().State(), c.State(), "%s %04X", tt.instruction.Name, tt.opcode)
	}
}

func TestInitialState(t *testing.T) {
	t.Parallel()
	c := New()

	// Test initial state
	assert.Equal(t, uint16(0x200), c.PC)
	assert.Equal(t, uint16(0), c.I)
	assert.Equal(t, uint8(0), c.SP)
	assert.Equal(t, uint8(0), c.DelayTimer)
	assert.Equal(t, uint8(0), c.SoundTimer)

	// Test register initialization
	for i := range 16 {
		assert.Equal(t, uint8(0), c.V[i], "V[%d] should be 0", i)
	}

	// Test stack initialization
	for i := range 16 {
		assert.Equal(t, uint16(0), c.Stack[i], "Stack[%d] should be 0", i)
	}
}

func TestAddOverflow(t *testing.T) {
	t.Parallel()
	c := New()

	// Test addition with carry
	c.V[0] = 0xFF
	c.V[1] = 0x02
	assert.NoError(t, execute(c, 0x8014)) // ADD V0, V1
	assert.Equal(t, uint8(0x01), c.V[0])
	assert.Equal(t, uint8(0x01), c.V[0xF], "Carry flag should be set")

	// Test addition without carry
	c.V[0] = 0x10
	c.V[1] = 0x20
	assert.NoError(t, execute(c, 0x8014)) // ADD V0, V1
	assert.Equal(t, uint8(0x30), c.V[0])
	assert.Equal(t, uint8(0x00), c.V[0xF], "Carry flag should be cleared")
}

func TestSubBorrow(t *testing.T) {
	t.Parallel()
	c := New()

	// Test subtraction without borrow (Vx > Vy)
	c.V[0] = 0x30
	c.V[1] = 0x10
	assert.NoError(t, execute(c, 0x8015)) // SUB V0, V1
	assert.Equal(t, uint8(0x20), c.V[0])
	assert.Equal(t, uint8(0x01), c.V[0xF], "No borrow flag should be set")

	// Test subtraction with borrow (Vx < Vy)
	c.V[0] = 0x10
	c.V[1] = 0x30
	assert.NoError(t, execute(c, 0x8015)) // SUB V0, V1
	assert.Equal(t, uint8(0xE0), c.V[0])
	assert.Equal(t, uint8(0x00), c.V[0xF], "Borrow flag should be cleared")

	// Test subtraction with equal values (Vx == Vy, no borrow)
	c.V[0] = 0x42
	c.V[1] = 0x42
	assert.NoError(t, execute(c, 0x8015)) // SUB V0, V1
	assert.Equal(t, uint8(0x00), c.V[0])
	assert.Equal(t, uint8(0x01), c.V[0xF], "No borrow flag should be set when equal")
}

func TestRandomization(t *testing.T) {
	t.Parallel()
	c := New()

	// Run random test multiple times to ensure it's actually randomizing
	var different bool
	firstResult := uint8(0)
	for i := range 100 {
		assert.NoError(t, execute(c, 0xC0FF)) // RND V0, 0xFF
		if i == 0 {
			firstResult = c.V[0]
		} else if c.V[0] != firstResult {
			different = true
			break
		}
	}
	assert.True(t, different, "RND should produce different results")
}

func TestLdVxK(t *testing.T) {
	c := New()

	assert.NoError(t, execute(c, 0xF00A)) // LD V0, K
	assert.Equal(t, uint16(0x200), c.PC)

	c.Key[5] = true
	assert.NoError(t, execute(c, 0xF00A))
	assert.Equal(t, uint16(0x200), c.PC)

	// The wait continues while the key is held. A second key does not replace it.
	c.Key[2] = true
	assert.NoError(t, execute(c, 0xF00A))
	assert.Equal(t, uint16(0x200), c.PC)

	// FX0A completes on key release, not while the selected key is held.
	c.Key[5] = false
	assert.NoError(t, execute(c, 0xF00A))
	assert.Equal(t, uint8(5), c.V[0])
	assert.Equal(t, uint16(0x202), c.PC)
}

func TestJpV0(t *testing.T) {
	c := New()
	c.V[0] = 0x10
	assert.NoError(t, execute(c, 0xB100)) // JP V0, 0x100
	assert.Equal(t, uint16(0x110), c.PC)  // PC should be 0x100 + V0 (0x10)
}

func TestSeRegisterRegister(t *testing.T) {
	c := New()
	c.V[0] = 0x12
	c.V[1] = 0x12
	assert.NoError(t, execute(c, 0x5010)) // SE V0, V1
	assert.Equal(t, uint16(0x204), c.PC)  // Should skip next instruction

	c.PC = 0x200
	c.V[1] = 0x13
	assert.NoError(t, execute(c, 0x5010)) // SE V0, V1
	assert.Equal(t, uint16(0x202), c.PC)  // Should not skip
}

func TestSneRegisterRegister(t *testing.T) {
	c := New()
	c.V[0] = 0x12
	c.V[1] = 0x13
	assert.NoError(t, execute(c, 0x9010)) // SNE V0, V1
	assert.Equal(t, uint16(0x204), c.PC)  // Should skip next instruction

	c.PC = 0x200
	c.V[1] = 0x12
	assert.NoError(t, execute(c, 0x9010)) // SNE V0, V1
	assert.Equal(t, uint16(0x202), c.PC)  // Should not skip
}

func TestLdDT(t *testing.T) {
	c := New()
	c.DelayTimer = 0x42
	assert.NoError(t, execute(c, 0xF007)) // LD V0, DT
	assert.Equal(t, uint8(0x42), c.V[0])
	assert.Equal(t, uint16(0x202), c.PC)

	c.V[0] = 0x24
	assert.NoError(t, execute(c, 0xF015)) // LD DT, V0
	assert.Equal(t, uint8(0x24), c.DelayTimer)
}

func TestLdST(t *testing.T) {
	c := New()
	c.V[0] = 0x42
	assert.NoError(t, execute(c, 0xF018)) // LD ST, V0
	assert.Equal(t, uint8(0x42), c.SoundTimer)
	assert.Equal(t, uint16(0x202), c.PC)
}

func TestLdF(t *testing.T) {
	glyphs := map[uint8][5]byte{
		0x0: {0xF0, 0x90, 0x90, 0x90, 0xF0},
		0xA: {0xF0, 0x90, 0xF0, 0x90, 0x90},
		0xF: {0xF0, 0x80, 0xF0, 0x80, 0x80},
	}

	for digit, glyph := range glyphs {
		c := New()
		c.V[0] = digit
		assert.NoError(t, execute(c, 0xF029)) // LD F, V0
		assert.Equal(t, glyph, [5]byte(c.Memory[c.I:]), "digit %X", digit)
		assert.Equal(t, uint16(0x202), c.PC)
	}
}

func TestLdBVxCorrectness(t *testing.T) {
	c := New()
	c.V[0] = 123
	c.I = 0x300
	assert.NoError(t, execute(c, 0xF033))      // LD B, V0
	assert.Equal(t, uint8(1), c.Memory[0x300]) // Hundreds
	assert.Equal(t, uint8(2), c.Memory[0x301]) // Tens
	assert.Equal(t, uint8(3), c.Memory[0x302]) // Ones
}

func TestLdIVxCorrectness(t *testing.T) {
	c := New()
	c.I = 0x300
	for i := range uint16(4) {
		c.V[i] = uint8(i + 1)
	}
	assert.NoError(t, execute(c, 0xF355)) // LD [I], V3
	for i := range uint16(4) {
		assert.Equal(t, uint8(i+1), c.Memory[0x300+i])
	}
	assert.Equal(t, uint16(0x304), c.I)
}

func TestLdVxICorrectness(t *testing.T) {
	c := New()
	c.I = 0x300
	for i := range uint16(4) {
		c.Memory[0x300+i] = uint8(i + 10)
	}
	assert.NoError(t, execute(c, 0xF365)) // LD V3, [I]
	for i := range uint16(4) {
		assert.Equal(t, uint8(i+10), c.V[i])
	}
	assert.Equal(t, uint16(0x304), c.I)
}

func TestAddI(t *testing.T) {
	c := New()
	c.I = 0x100
	c.V[0] = 0x50
	assert.NoError(t, execute(c, 0xF01E)) // ADD I, V0
	assert.Equal(t, uint16(0x150), c.I)
	assert.Equal(t, uint16(0x202), c.PC)
}

func TestUpdateTimers(t *testing.T) {
	c := New()
	c.DelayTimer = 10
	c.SoundTimer = 5
	c.drewThisFrame = true

	c.UpdateTimers()
	assert.Equal(t, uint8(9), c.DelayTimer)
	assert.Equal(t, uint8(4), c.SoundTimer)
	assert.False(t, c.drewThisFrame)

	// Test that timers don't go below 0
	for range 10 {
		c.UpdateTimers()
	}
	assert.Equal(t, uint8(0), c.DelayTimer)
	assert.Equal(t, uint8(0), c.SoundTimer)
}

func TestReset(t *testing.T) {
	quirks := Quirks{
		ShiftUsesVX: true,
	}
	c := New(WithQuirks(quirks))

	// Modify state
	c.PC = 0x300
	c.SP = 5
	c.I = 0x123
	c.Memory[0] = 0
	c.Memory[0x200] = 1
	c.V[0] = 0x42
	c.Stack[0] = 0x200
	c.Display[0] = 1
	c.Key[0] = true
	c.DelayTimer = 10
	c.SoundTimer = 5
	c.RedrawScreen = true
	c.keyWait = KeyWait{
		Active:   true,
		Pressed:  true,
		Key:      4,
		Register: 3,
	}
	c.drewThisFrame = true

	c.Reset()

	// Verify reset state
	assert.Equal(t, uint16(0x200), c.PC)
	assert.Equal(t, uint8(0), c.SP)
	assert.Equal(t, uint16(0), c.I)
	assert.Equal(t, uint8(0), c.V[0])
	assert.Equal(t, uint16(0), c.Stack[0])
	assert.Equal(t, uint8(0), c.Display[0])
	assert.False(t, c.Key[0])
	assert.Equal(t, uint8(0), c.DelayTimer)
	assert.Equal(t, uint8(0), c.SoundTimer)
	assert.False(t, c.RedrawScreen)
	assert.Equal(t, KeyWait{}, c.keyWait)
	assert.False(t, c.drewThisFrame)
	assert.Equal(t, uint8(0), c.Memory[0x200])
	assert.Equal(t, quirks, c.quirks)

	// Verify font data is preserved
	assert.Equal(t, fontSet[0], c.Memory[0])
}

func TestStateRoundTrip(t *testing.T) {
	c := New()

	// Modify state
	c.PC = 0x300
	c.SP = 5
	c.I = 0x123
	c.V[0] = 0x42
	c.Stack[0] = 0x200
	c.Display[0] = 1
	c.Key[0] = true
	c.DelayTimer = 10
	c.SoundTimer = 5
	c.RedrawScreen = true
	c.keyWait = KeyWait{
		Active:   true,
		Pressed:  true,
		Key:      3,
		Register: 2,
	}
	c.drewThisFrame = true

	// Get state
	state := c.State()
	assert.Equal(t, uint16(0x300), state.PC)
	assert.Equal(t, uint16(0x123), state.I)
	assert.Equal(t, uint8(0x42), state.V[0])
	assert.Equal(t, uint8(10), state.DelayTimer)
	assert.Equal(t, c.keyWait, state.KeyWait)
	assert.True(t, state.DrewThisFrame)

	// Each field has a value that is not zero, thus a zero field was not copied.
	fields := reflect.ValueOf(state)
	for i := range fields.NumField() {
		assert.False(t, fields.Field(i).IsZero(), "State does not copy %s", fields.Type().Field(i).Name)
	}

	// Create new CPU and set state
	c2 := New()
	c2.SetState(state)
	assert.True(t, state == c2.State(), "SetState does not restore each field")
	assert.Equal(t, uint16(0x300), c2.PC)
	assert.Equal(t, uint16(0x123), c2.I)
	assert.Equal(t, uint8(0x42), c2.V[0])
	assert.Equal(t, uint8(10), c2.DelayTimer)
	assert.Equal(t, c.keyWait, c2.keyWait)
	assert.True(t, c2.drewThisFrame)
}

func TestDrwClipping(t *testing.T) {
	c := New()

	c.V[0] = 62
	c.V[1] = 0
	c.I = 0x300
	c.Memory[0x300] = 0xFF

	assert.NoError(t, execute(c, 0xD011)) // DRW V0, V1, 1

	assert.Equal(t, uint8(1), c.Display[62])
	assert.Equal(t, uint8(1), c.Display[63])
	assert.Equal(t, uint8(0), c.Display[0])

	c = New()
	c.V[0] = 0
	c.V[1] = 31
	c.I = 0x300
	c.Memory[0x300] = 0xFF
	c.Memory[0x301] = 0xFF

	assert.NoError(t, execute(c, 0xD012)) // DRW V0, V1, 2

	assert.Equal(t, uint8(1), c.Display[31*64])
	assert.Equal(t, uint8(0), c.Display[0])
}

func TestArithmeticReadsVFBeforeWritingFlag(t *testing.T) {
	// Bug: writing VF before evaluating the result corrupted instructions that
	// used VF as either source or destination.
	tests := []struct {
		name                                  string
		opcode, firstRegister, secondRegister uint16
		firstValue, secondValue, wantValue    byte
		register                              uint16
		wantVF                                byte
	}{
		{
			name: "add with VF source", opcode: 0x80F4,
			firstRegister: 0, firstValue: 200, secondRegister: 0xf, secondValue: 100, wantValue: 44, wantVF: 1,
		},
		{
			name: "add with VF destination", opcode: 0x8F14,
			firstRegister: 0xf, firstValue: 200, secondRegister: 1, secondValue: 100,
			register: 0xf, wantValue: 1, wantVF: 1,
		},
		{
			name: "subtract with VF source", opcode: 0x80F5,
			firstRegister: 0, firstValue: 95, secondRegister: 0xf, secondValue: 100, wantValue: 251,
		},
		{
			name: "reverse subtract with VF source", opcode: 0x80F7,
			firstRegister: 0, firstValue: 105, secondRegister: 0xf, secondValue: 100, wantValue: 251,
		},
		{
			name: "shift right with VF source", opcode: 0x80F6,
			firstRegister: 0xf, firstValue: 61, wantValue: 30, wantVF: 1,
		},
		{
			name: "shift left with VF destination", opcode: 0x8FFE,
			firstRegister: 0xf, firstValue: 188, secondRegister: 0xf, secondValue: 188,
			register: 0xf, wantValue: 1, wantVF: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := New()
			c.V[tt.firstRegister] = tt.firstValue
			c.V[tt.secondRegister] = tt.secondValue

			assert.NoError(t, execute(c, tt.opcode))
			assert.Equal(t, tt.wantValue, c.V[tt.register])
			assert.Equal(t, tt.wantVF, c.V[0xf])
		})
	}
}

func TestCompatibilityQuirks(t *testing.T) {
	quirks := Quirks{
		DisplayWaitDisabled: true,
		JumpUsesVX:          true,
		LoadStoreLeavesI:    true,
		LogicPreservesVF:    true,
		ShiftUsesVX:         true,
		WrapSprites:         true,
	}
	c := New(nil, WithQuirks(quirks))
	assert.Equal(t, quirks, c.quirks)

	c.V[0] = 4
	c.V[1] = 1
	assert.NoError(t, execute(c, 0x8016)) // SHR V0
	assert.Equal(t, uint8(2), c.V[0])
	assert.NoError(t, execute(c, 0x801E)) // SHL V0
	assert.Equal(t, uint8(4), c.V[0])

	c.V[0] = 0x12
	c.V[1] = 0x34
	for _, opcode := range []uint16{0x8011, 0x8012, 0x8013} { // OR, AND and XOR V0, V1
		c.V[0xf] = 0x7f
		assert.NoError(t, execute(c, opcode))
		assert.Equal(t, uint8(0x7f), c.V[0xf], "opcode %04X", opcode)
	}

	c.I = 0x300
	for _, opcode := range []uint16{0xF155, 0xF165} { // LD [I], V1 and LD V1, [I]
		assert.NoError(t, execute(c, opcode))
		assert.Equal(t, uint16(0x300), c.I, "opcode %04X", opcode)
	}

	c.V[0] = 1
	c.V[1] = 2
	assert.NoError(t, execute(c, 0xB123)) // JP V1, 0x123
	assert.Equal(t, uint16(0x125), c.PC)

	c.V[0] = 62
	c.V[1] = 31
	c.I = 0x300
	c.Memory[0x300] = 0xff
	c.Memory[0x301] = 0x80
	assert.NoError(t, execute(c, 0xD012)) // DRW V0, V1, 2
	assert.Equal(t, uint8(1), c.Display[62])
	assert.Equal(t, uint8(1), c.Display[31*displayWidth+62])
	assert.Equal(t, uint8(1), c.Display[31*displayWidth])

	assert.NoError(t, execute(c, 0xD012)) // DRW V0, V1, 2
	assert.Equal(t, uint8(0), c.Display[62])
}

func TestDisplayWait(t *testing.T) {
	c := New()
	c.I = 0x300
	c.Memory[0x300] = 0x80

	assert.NoError(t, execute(c, 0xD001)) // DRW V0, V0, 1
	assert.Equal(t, uint16(0x202), c.PC)
	assert.Equal(t, uint8(1), c.Display[0])

	assert.NoError(t, execute(c, 0xD001)) // DRW V0, V0, 1
	assert.Equal(t, uint16(0x202), c.PC)
	assert.Equal(t, uint8(1), c.Display[0])

	c.UpdateTimers()
	assert.NoError(t, execute(c, 0xD001)) // DRW V0, V0, 1
	assert.Equal(t, uint16(0x204), c.PC)
	assert.Equal(t, uint8(0), c.Display[0])
}

func TestDrwZeroHeight(t *testing.T) {
	c := New()
	c.I = 0xffff // a sprite without rows reads no memory
	c.V[0xf] = 1

	assert.NoError(t, execute(c, 0xD000)) // DRW V0, V0, 0
	assert.Equal(t, uint8(0), c.V[0xf])
	assert.Equal(t, uint16(0x202), c.PC)
}
