package chip8

import (
	"fmt"
	"sync"
)

const (
	displayHeight = 32
	displayWidth  = 64

	flagRegister          = 0xF // VF receives the carry, borrow, shift, and collision flags
	initialProgramCounter = 0x200
	opcodeSize            = 2 // Bytes per opcode
)

// KeyWait is the state of an FX0A instruction that waits for a key.
type KeyWait struct {
	// Active reports that an FX0A instruction waits for a key press and release.
	Active bool
	// Pressed reports that a key press is latched and its release is awaited.
	Pressed bool
	// Key is the latched key.
	Key uint8
	// Register is the destination register for the key.
	Register uint8
}

// State represents complete Chip-8 VM state for save/load and debugging.
type State struct {
	Memory       [4096]byte                         // Full 4KB memory
	V            [16]byte                           // General-purpose registers V0-VF
	Stack        [16]uint16                         // Call stack
	Display      [displayWidth * displayHeight]byte // Display buffer
	Key          [16]bool                           // Keypad state
	I            uint16                             // Index register
	PC           uint16                             // Program counter
	SP           uint8                              // Stack pointer
	DelayTimer   byte                               // Delay timer value
	SoundTimer   byte                               // Sound timer value
	RedrawScreen bool                               // Screen redraw flag

	KeyWait       KeyWait // Pending FX0A key wait
	DrewThisFrame bool    // A sprite was drawn since the last 60 Hz tick
}

// CPU represents a CHIP-8 virtual machine with serialized execution and snapshots.
type CPU struct {
	// Memory and registers
	Memory [4096]byte // 4KB memory ($000-$FFF)
	V      [16]byte   // 16 general-purpose registers (V0-VF, VF used as flag)
	I      uint16     // Index register
	PC     uint16     // Program counter

	// Stack for subroutine calls
	Stack [16]uint16 // Call stack (16 levels deep)
	SP    uint8      // Stack pointer

	// Timers (count down at 60Hz when non-zero)
	DelayTimer byte // Delay timer for timing events
	SoundTimer byte // Sound timer (beep when non-zero)

	// Input
	Key [16]bool // Hexadecimal keypad state (0-F). Use SetKey while another goroutine calls Step.

	// Display
	Display      [displayWidth * displayHeight]byte // 64x32 monochrome display
	RedrawScreen bool                               // Set when screen needs redraw

	quirks        Quirks
	keyWait       KeyWait
	drewThisFrame bool
	mu            sync.RWMutex // Thread-safe access protection
}

// New creates a new CPU.
func New(optionList ...Option) *CPU {
	opts := newOptions(optionList...)
	c := &CPU{
		quirks: opts.quirks,
	}
	c.Reset()

	return c
}

// Step executes the next instruction in the CPU.
func (c *CPU) Step() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.PC >= uint16(len(c.Memory)-1) {
		return fmt.Errorf("%w: PC=0x%03X", ErrMemoryOutOfBounds, c.PC)
	}

	word := uint16(c.Memory[c.PC])<<8 | uint16(c.Memory[c.PC+1])

	for _, opcode := range Opcodes[word>>12] {
		if word&opcode.Info.Mask == opcode.Info.Value {
			return opcode.Instruction.Emulation(c, word)
		}
	}

	return fmt.Errorf("%w: %04X", ErrUnknownOpcode, word)
}

// SetKey sets the state of a key of the hexadecimal keypad. It is safe to call
// SetKey while another goroutine calls Step. It returns ErrKeyIndexOutOfBounds
// for a key above 0xF.
func (c *CPU) SetKey(key uint8, pressed bool) error {
	if int(key) >= len(c.Key) {
		return fmt.Errorf("%w: 0x%X", ErrKeyIndexOutOfBounds, key)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.Key[key] = pressed

	return nil
}

// UpdateTimers advances the 60 Hz timer and display cadence by one tick.
func (c *CPU) UpdateTimers() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.drewThisFrame = false
	if c.DelayTimer > 0 {
		c.DelayTimer--
	}

	if c.SoundTimer > 0 {
		c.SoundTimer--
	}
}

// Reset resets the CPU to its initial state. It clears the program memory and
// keeps the quirks.
func (c *CPU) Reset() {
	state := State{
		PC: initialProgramCounter,
	}
	copy(state.Memory[:], fontSet[:])

	c.SetState(state)
}

// State returns a copy of the CPU state for safe access.
func (c *CPU) State() State {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return State{
		Memory:       c.Memory,
		V:            c.V,
		Stack:        c.Stack,
		Display:      c.Display,
		Key:          c.Key,
		I:            c.I,
		PC:           c.PC,
		SP:           c.SP,
		DelayTimer:   c.DelayTimer,
		SoundTimer:   c.SoundTimer,
		RedrawScreen: c.RedrawScreen,

		KeyWait:       c.keyWait,
		DrewThisFrame: c.drewThisFrame,
	}
}

// SetState sets the CPU state from a snapshot.
func (c *CPU) SetState(state State) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.Memory = state.Memory
	c.V = state.V
	c.Stack = state.Stack
	c.Display = state.Display
	c.Key = state.Key
	c.I = state.I
	c.PC = state.PC
	c.SP = state.SP
	c.DelayTimer = state.DelayTimer
	c.SoundTimer = state.SoundTimer
	c.RedrawScreen = state.RedrawScreen

	c.keyWait = state.KeyWait
	c.drewThisFrame = state.DrewThisFrame
}

// updatePC increments the program counter to the next instruction and optionally skips the following instruction.
func (c *CPU) updatePC(skipInstruction bool) {
	c.PC += opcodeSize
	if skipInstruction {
		c.PC += opcodeSize
	}
}
