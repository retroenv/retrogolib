package chip8

import (
	"fmt"
	"math/rand/v2"
	"slices"
)

// ldVxK waits for a key press and release before resuming execution.
func (c *CPU) ldVxK(reg uint16) error {
	if !c.keyWait.Active {
		c.keyWait = KeyWait{
			Active:   true,
			Register: uint8(reg),
		}
	}

	// A restored snapshot can carry invalid indices.
	if c.keyWait.Register >= uint8(len(c.V)) || c.keyWait.Key >= uint8(len(c.Key)) {
		return fmt.Errorf("%w: key wait register 0x%X, key 0x%X", ErrRegisterOutOfBounds, c.keyWait.Register, c.keyWait.Key)
	}

	if !c.keyWait.Pressed {
		if key := slices.Index(c.Key[:], true); key >= 0 {
			c.keyWait.Pressed = true
			c.keyWait.Key = uint8(key)
		}

		return nil
	}

	if c.Key[c.keyWait.Key] {
		return nil
	}

	c.V[c.keyWait.Register] = c.keyWait.Key
	c.PC += opcodeSize
	c.keyWait = KeyWait{}

	return nil
}

// ldFVx implements LD F, Vx instruction (set I to font location)
func (c *CPU) ldFVx(reg uint16) error {
	fontIndex := c.V[reg]
	if fontIndex > 15 {
		return fmt.Errorf("%w: 0x%X", ErrFontIndexOutOfBounds, fontIndex)
	}
	c.I = uint16(fontIndex) * fontGlyphSize
	c.PC += opcodeSize

	return nil
}

// ldBVx implements LD B, Vx instruction (store BCD representation)
func (c *CPU) ldBVx(reg uint16) error {
	if !c.indexInBounds(3) {
		return fmt.Errorf("%w: I=0x%03X", ErrMemoryOutOfBounds, c.I)
	}
	value := c.V[reg]
	c.Memory[c.I] = value / 100
	c.Memory[c.I+1] = value / 10 % 10
	c.Memory[c.I+2] = value % 10
	c.PC += opcodeSize

	return nil
}

// ldIVx implements LD [I], Vx instruction (store registers V0 through Vx in memory)
func (c *CPU) ldIVx(reg uint16) error {
	count := reg + 1
	if !c.indexInBounds(count) {
		return fmt.Errorf("%w: I=0x%03X, reg=0x%X", ErrMemoryOutOfBounds, c.I, reg)
	}
	copy(c.Memory[c.I:], c.V[:count])
	c.advanceIndex(count)
	c.PC += opcodeSize

	return nil
}

// ldVxI implements LD Vx, [I] instruction (read registers V0 through Vx from memory)
func (c *CPU) ldVxI(reg uint16) error {
	count := reg + 1
	if !c.indexInBounds(count) {
		return fmt.Errorf("%w: I=0x%03X, reg=0x%X", ErrMemoryOutOfBounds, c.I, reg)
	}
	copy(c.V[:count], c.Memory[c.I:])
	c.advanceIndex(count)
	c.PC += opcodeSize

	return nil
}

// indexInBounds reports whether memory contains the given number of bytes at I.
func (c *CPU) indexInBounds(count uint16) bool {
	return int(c.I)+int(count) <= len(c.Memory)
}

// advanceIndex moves I to the address after the registers that FX55 or FX65 copied.
func (c *CPU) advanceIndex(count uint16) {
	if !c.quirks.LoadStoreLeavesI {
		c.I += count
	}
}

// keyPressed returns the state of the key that a register selects.
func (c *CPU) keyPressed(reg uint16) (bool, error) {
	key := c.V[reg]
	if int(key) >= len(c.Key) {
		return false, fmt.Errorf("%w: 0x%X", ErrKeyIndexOutOfBounds, key)
	}

	return c.Key[key], nil
}

// shiftOperand returns the value that 8XY6 or 8XYE shifts.
func (c *CPU) shiftOperand(param uint16) byte {
	if c.quirks.ShiftUsesVX {
		return c.V[registerX(param)]
	}

	return c.V[registerY(param)]
}

// subtract writes left minus right to a register. VF is 1 if there is no borrow.
func (c *CPU) subtract(reg uint16, left, right byte) {
	flag := byte(0)
	if left >= right {
		flag = 1
	}

	c.writeArithmeticResult(reg, left-right, flag)
}

func (c *CPU) writeArithmeticResult(reg uint16, result, flag byte) {
	// VF may also be an operand or the destination, so consume operands first
	// and write the flag last as the original interpreter does.
	c.V[reg] = result
	c.V[flagRegister] = flag
}

// writeLogicResult writes the result of 8XY1, 8XY2, or 8XY3 and clears VF last
// as the original interpreter does.
func (c *CPU) writeLogicResult(reg uint16, result byte) {
	c.V[reg] = result
	if !c.quirks.LogicPreservesVF {
		c.V[flagRegister] = 0
	}
}

// drawSprite draws the sprite rows at address I and sets VF on a collision.
func (c *CPU) drawSprite(x, y, height uint16) {
	for yLine := range height {
		drawY := y + yLine
		if drawY >= displayHeight {
			if !c.quirks.WrapSprites {
				break
			}
			drawY %= displayHeight
		}

		c.drawSpriteRow(x, drawY, c.Memory[c.I+yLine])
	}
}

func (c *CPU) drawSpriteRow(x, y uint16, sprite byte) {
	for xLine := range uint16(8) {
		drawX := x + xLine
		if drawX >= displayWidth {
			if !c.quirks.WrapSprites {
				break
			}
			drawX %= displayWidth
		}

		if (sprite & (0x80 >> xLine)) == 0 {
			continue
		}

		index := drawX + y*displayWidth
		if c.Display[index] == 1 {
			c.V[flagRegister] = 1
		}

		c.Display[index] ^= 1
	}
}

// registerX returns the index of the register operand Vx, the X nibble of an opcode.
func registerX(param uint16) uint16 {
	return (param & 0x0F00) >> 8
}

// registerY returns the index of the register operand Vy, the Y nibble of an opcode.
func registerY(param uint16) uint16 {
	return (param & 0x00F0) >> 4
}

// cls clears the display.
func cls(c *CPU, _ uint16) error {
	clear(c.Display[:])
	c.RedrawScreen = true
	c.PC += opcodeSize

	return nil
}

// ret returns from a subroutine.
func ret(c *CPU, _ uint16) error {
	if c.SP == 0 {
		return fmt.Errorf("%w: cannot return from subroutine", ErrStackUnderflow)
	}
	// A restored snapshot can carry an invalid stack pointer.
	if int(c.SP) > len(c.Stack) {
		return fmt.Errorf("%w: SP=%d", ErrStackOverflow, c.SP)
	}
	c.SP--
	c.PC = c.Stack[c.SP] // PC already contains return address (next instruction)

	return nil
}

// jp jumps to an address and optionally adds V0, or VX with a quirk, to the address.
func jp(c *CPU, param uint16) error {
	mode := param >> 12
	addr := param & 0x0FFF

	switch mode {
	case 0x1: // JP addr
		c.PC = addr

	case 0xb: // JP V0, addr
		register := uint16(0)
		if c.quirks.JumpUsesVX {
			register = registerX(param)
		}

		c.PC = addr + uint16(c.V[register])

	default:
		return fmt.Errorf("invalid mode for jp: %04X", mode)
	}

	return nil
}

// call calls a subroutine.
func call(c *CPU, param uint16) error {
	if c.SP >= uint8(len(c.Stack)) {
		return fmt.Errorf("%w: cannot call subroutine", ErrStackOverflow)
	}
	c.Stack[c.SP] = c.PC + opcodeSize // Save return address (next instruction)
	c.SP++
	c.PC = param & 0x0FFF

	return nil
}

// se skips the next instruction if the register equals a value/register.
func se(c *CPU, param uint16) error {
	mode := param >> 12
	x := registerX(param)

	switch mode {
	case 0x3: // SE Vx, byte
		c.updatePC(c.V[x] == byte(param))

	case 0x5: // SE Vx, Vy
		c.updatePC(c.V[x] == c.V[registerY(param)])

	default:
		return fmt.Errorf("invalid mode for se: %04X", mode)
	}

	return nil
}

// sne skips the next instruction if the register does not equal a value/register.
func sne(c *CPU, param uint16) error {
	mode := param >> 12
	x := registerX(param)

	switch mode {
	case 0x4: // SNE Vx, byte
		c.updatePC(c.V[x] != byte(param))

	case 0x9: // SNE Vx, Vy
		c.updatePC(c.V[x] != c.V[registerY(param)])

	default:
		return fmt.Errorf("invalid mode for sne: %04X", mode)
	}

	return nil
}

// or performs a bitwise OR operation on two registers.
func or(c *CPU, param uint16) error {
	x := registerX(param)
	c.writeLogicResult(x, c.V[x]|c.V[registerY(param)])
	c.PC += opcodeSize

	return nil
}

// xor performs a bitwise XOR operation on two registers.
func xor(c *CPU, param uint16) error {
	x := registerX(param)
	c.writeLogicResult(x, c.V[x]^c.V[registerY(param)])
	c.PC += opcodeSize

	return nil
}

// add adds a value/register to a register.
func add(c *CPU, param uint16) error {
	mode := param >> 12
	x := registerX(param)
	value := byte(param)

	switch {
	case mode == 0x7: // ADD Vx, byte
		c.V[x] += value

	case mode == 0x8: // ADD Vx, Vy
		result := uint16(c.V[x]) + uint16(c.V[registerY(param)])
		c.writeArithmeticResult(x, byte(result), byte(result>>8))

	case mode == 0xf && value == 0x1e: // ADD I, Vx
		c.I += uint16(c.V[x])

	default:
		return fmt.Errorf("invalid mode for add: %04X", mode)
	}

	c.PC += opcodeSize

	return nil
}

// sub subtracts register Vy from register Vx.
func sub(c *CPU, param uint16) error {
	x := registerX(param)
	c.subtract(x, c.V[x], c.V[registerY(param)])
	c.PC += opcodeSize

	return nil
}

// ld loads a value/register into a register.
func ld(c *CPU, param uint16) error {
	mode := param >> 12
	x := registerX(param)

	switch mode {
	case 0x6: // LD Vx, byte
		c.V[x] = byte(param)

	case 0x8: // LD Vx, Vy
		c.V[x] = c.V[registerY(param)]

	case 0xa: // LD I, addr
		c.I = param & 0x0FFF

	case 0xf:
		return ldF(c, param)

	default:
		return fmt.Errorf("invalid mode for ld: %04X", mode)
	}

	c.PC += opcodeSize

	return nil
}

// ldF executes the LD forms that the low byte of an FXNN opcode selects.
func ldF(c *CPU, param uint16) error {
	value := byte(param)
	x := registerX(param)

	switch value {
	case 0x07: // LD Vx, DT
		c.V[x] = c.DelayTimer
	case 0x0a: // LD Vx, K
		return c.ldVxK(x)
	case 0x15: // LD DT, Vx
		c.DelayTimer = c.V[x]
	case 0x18: // LD ST, Vx
		c.SoundTimer = c.V[x]
	case 0x29: // LD F, Vx
		return c.ldFVx(x)
	case 0x33: // LD B, Vx
		return c.ldBVx(x)
	case 0x55: // LD [I], Vx
		return c.ldIVx(x)
	case 0x65: // LD Vx, [I]
		return c.ldVxI(x)
	default:
		return fmt.Errorf("invalid value for ldF: %04X", value)
	}

	c.PC += opcodeSize

	return nil
}

// and performs a bitwise AND operation on two registers.
func and(c *CPU, param uint16) error {
	x := registerX(param)
	c.writeLogicResult(x, c.V[x]&c.V[registerY(param)])
	c.PC += opcodeSize

	return nil
}

// drw displays n-byte sprite starting at memory location I at (Vx, Vy), set VF = collision.
func drw(c *CPU, param uint16) error {
	// The original interpreter could execute at most one draw per vertical blank.
	if !c.quirks.DisplayWaitDisabled && c.drewThisFrame {
		return nil
	}

	x := uint16(c.V[registerX(param)]) % displayWidth
	y := uint16(c.V[registerY(param)]) % displayHeight
	height := param & 0x000F

	// A sprite without rows reads no memory, thus each index is valid.
	if height > 0 && !c.indexInBounds(height) {
		return fmt.Errorf("%w: sprite I=0x%03X, height=%d", ErrMemoryOutOfBounds, c.I, height)
	}

	c.V[flagRegister] = 0
	c.drawSprite(x, y, height)

	c.RedrawScreen = true
	c.drewThisFrame = true
	c.PC += opcodeSize

	return nil
}

// rnd generates a random number and performs a bitwise AND operation on it.
func rnd(c *CPU, param uint16) error {
	c.V[registerX(param)] = byte(rand.IntN(256)) & byte(param)
	c.PC += opcodeSize

	return nil
}

// shl shifts a register left by one.
func shl(c *CPU, param uint16) error {
	value := c.shiftOperand(param)
	c.writeArithmeticResult(registerX(param), value<<1, value>>7)
	c.PC += opcodeSize

	return nil
}

// shr shifts a register right by one.
func shr(c *CPU, param uint16) error {
	value := c.shiftOperand(param)
	c.writeArithmeticResult(registerX(param), value>>1, value&0x1)
	c.PC += opcodeSize

	return nil
}

// skp skips the next instruction if the key with the value of Vx is pressed.
func skp(c *CPU, param uint16) error {
	pressed, err := c.keyPressed(registerX(param))
	if err != nil {
		return err
	}
	c.updatePC(pressed)

	return nil
}

// sknp skips the next instruction if the key with the value of Vx is not pressed.
func sknp(c *CPU, param uint16) error {
	pressed, err := c.keyPressed(registerX(param))
	if err != nil {
		return err
	}
	c.updatePC(!pressed)

	return nil
}

// subn subtracts register Vx from register Vy and stores the result in Vx.
func subn(c *CPU, param uint16) error {
	x := registerX(param)
	c.subtract(x, c.V[registerY(param)], c.V[x])
	c.PC += opcodeSize

	return nil
}
