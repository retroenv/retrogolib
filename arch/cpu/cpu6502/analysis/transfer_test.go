package analysis

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/retroenv/retrogolib/analysis/knownbits"
	cpuanalysis "github.com/retroenv/retrogolib/arch/cpu/analysis"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

const (
	trialsPerOpcode = 300

	decimalMask = 1 << decimalFlag
	storedFlags = 0xff &^ statusUnused
)

type effects = cpuanalysis.Result[Resource, uint8, Address]

// concrete holds one CPU state that the abstract facts must describe.
type concrete struct {
	a, x, y, sp, p byte
	pc             uint16
}

// recordingBus records accesses and can restore its content.
type recordingBus struct {
	data   [0x10000]byte
	reads  set.Set[uint16]
	writes map[uint16]byte // Original values.
}

func (bus *recordingBus) Read(address uint16) byte {
	bus.reads.Add(address)

	return bus.data[address]
}

func (bus *recordingBus) Write(address uint16, value byte) {
	if _, found := bus.writes[address]; !found {
		bus.writes[address] = bus.data[address]
	}
	bus.data[address] = value
}

func (bus *recordingBus) restore() {
	for address, value := range bus.writes {
		bus.data[address] = value
	}
	bus.reads = set.New[uint16]()
	bus.writes = map[uint16]byte{}
}

// TestTransferMatchesEmulation compares each opcode with the CPU emulation.
// Full input facts must give the exact result. Partial facts must permit it.
func TestTransferMatchesEmulation(t *testing.T) {
	t.Parallel()

	unstable := set.NewFromSlice([]string{
		cpu6502.AneName, cpu6502.LxaName, cpu6502.ShaName, cpu6502.ShxName, cpu6502.ShyName, cpu6502.TasName,
	})

	for code := range 256 {
		instruction := cpu6502.Opcodes[code].Instruction
		t.Run(fmt.Sprintf("%02x %s", code, instruction.Name), func(t *testing.T) {
			t.Parallel()
			random := rand.New(rand.NewPCG(1, uint64(code)))
			bus := &recordingBus{}
			for address := range bus.data {
				bus.data[address] = byte(random.Uint32())
			}

			for range trialsPerOpcode {
				bus.restore()
				before := randomState(random)
				bus.data[before.pc] = byte(code)

				if unstable.Contains(instruction.Name) {
					checkUnstable(t, bus, before)
					continue
				}
				checkExact(t, bus, before)
				checkPartial(t, bus, before, random)
			}
		})
	}
}

func checkUnstable(t *testing.T, bus *recordingBus, before concrete) {
	t.Helper()

	var result effects
	Transfer(&result, bus.decode(t, before.pc), before.facts(), nil)
	assert.Equal(t, cpuanalysis.UnsupportedOpcode, result.Reason)
	assert.False(t, result.EffectsComplete)
	assert.Equal(t, Registers{}, before.facts().After(&result))
}

func checkExact(t *testing.T, bus *recordingBus, before concrete) {
	t.Helper()

	before.p &^= decimalMask
	ins := bus.decode(t, before.pc)
	var result effects
	Transfer(&result, ins, before.facts(), func(address uint16) (byte, bool) {
		return bus.data[address], true
	})
	after := bus.step(t, before)
	defer bus.restore()

	checkResult(t, &result, ins, bus, after)
	assert.Equal(t, after.facts(), before.facts().After(&result))

	written := set.New[uint16]()
	for _, event := range result.Memory {
		assert.True(t, event.Address.Known)
		_, known := event.Value.Constant(registerWidth)
		assert.True(t, known)
		if event.Kind == cpuanalysis.MemoryWrite {
			written.Add(event.Address.Value)
		}
	}
	assert.Len(t, bus.writes, len(written))
}

func checkPartial(t *testing.T, bus *recordingBus, before concrete, random *rand.Rand) {
	t.Helper()

	facts := before.facts()
	for _, resource := range []Resource{Accumulator, IndexX, IndexY, StackPointer, Status} {
		// Keep complete registers often so that indexed addresses stay known.
		if random.IntN(2) == 0 {
			register := facts.register(resource)
			mask := byte(random.Uint32())
			register.KnownZero &= mask
			register.KnownOne &= mask
		}
	}

	stable := uint16(random.Uint32())
	ins := bus.decode(t, before.pc)
	var result effects
	Transfer(&result, ins, facts, func(address uint16) (byte, bool) {
		return bus.data[address], (address^stable)&1 == 0
	})
	after := bus.step(t, before)
	defer bus.restore()

	checkResult(t, &result, ins, bus, after)
	got := facts.After(&result)
	want := after.facts()
	for _, resource := range []Resource{Accumulator, IndexX, IndexY, StackPointer, Status} {
		actual := *got.register(resource)
		exact := *want.register(resource)
		assert.Equal(t, exact.KnownZero, exact.KnownZero|actual.KnownZero)
		assert.Equal(t, exact.KnownOne, exact.KnownOne|actual.KnownOne)
	}
}

// checkResult checks the memory events, the branch condition and the record rules.
func checkResult(t *testing.T, result *effects, ins cpu6502.Decoded, bus *recordingBus, after concrete) {
	t.Helper()

	assert.Equal(t, cpuanalysis.Supported, result.Reason)
	assert.True(t, result.EffectsComplete)
	assert.True(t, result.Valid(resourceWidth))

	for _, event := range result.Memory {
		if !event.Address.Known {
			continue
		}
		address := event.Address.Value
		if event.Kind == cpuanalysis.MemoryRead {
			assert.True(t, bus.reads.Contains(address))
			continue
		}

		_, written := bus.writes[address]
		assert.True(t, written)
		permitted, valid := knownbits.Contains(registerWidth, event.Value, bus.data[address])
		assert.True(t, valid)
		assert.True(t, permitted)
	}

	if result.Flow != cpuanalysis.FlowBranch {
		return
	}
	switch result.Condition {
	case knownbits.BitClear:
		assert.Equal(t, ins.Following(), after.pc)
	case knownbits.BitSet:
		assert.Equal(t, ins.Relative(), after.pc)
	}
}

func randomState(random *rand.Rand) concrete {
	return concrete{
		a:  byte(random.Uint32()),
		x:  byte(random.Uint32()),
		y:  byte(random.Uint32()),
		sp: byte(random.Uint32()),
		p:  byte(random.Uint32()) & storedFlags,
		pc: 0x8000 | uint16(random.IntN(0x7000)),
	}
}

func (state concrete) facts() Registers {
	status := constant(state.p)
	status.KnownZero &= storedFlags
	status.KnownOne &= storedFlags

	return Registers{
		A:  constant(state.a),
		X:  constant(state.x),
		Y:  constant(state.y),
		SP: constant(state.sp),
		P:  status,
	}
}

func (bus *recordingBus) decode(t *testing.T, pc uint16) cpu6502.Decoded {
	t.Helper()

	ins, ok := cpu6502.Decode(pc, bus.data[pc:pc+cpu6502.MaxOpcodeSize])
	assert.True(t, ok)

	return ins
}

func (bus *recordingBus) step(t *testing.T, before concrete) concrete {
	t.Helper()

	memory, err := cpu6502.NewMemory(bus)
	assert.NoError(t, err)
	cpu, err := cpu6502.New(memory)
	assert.NoError(t, err)
	bus.reads = set.New[uint16]()

	cpu.A = before.a
	cpu.X = before.x
	cpu.Y = before.y
	cpu.SP = before.sp
	cpu.PC = before.pc
	cpu.Flags = cpu6502.Flags{
		C: before.p & 1,
		Z: before.p >> 1 & 1,
		I: before.p >> 2 & 1,
		D: before.p >> 3 & 1,
		U: 1, // The CPU always keeps this flag set.
		V: before.p >> 6 & 1,
		N: before.p >> 7,
	}
	assert.NoError(t, cpu.Step())

	return concrete{
		a:  cpu.A,
		x:  cpu.X,
		y:  cpu.Y,
		sp: cpu.SP,
		p:  cpu.GetFlags() & storedFlags,
		pc: cpu.PC,
	}
}

func decode(t *testing.T, data ...byte) cpu6502.Decoded {
	t.Helper()

	ins, ok := cpu6502.Decode(0x8000, data)
	assert.True(t, ok)

	return ins
}

// TestUnknownStoreAddress checks that a store through an unknown index stays
// visible. The previous API returned the same result as for a NOP.
func TestUnknownStoreAddress(t *testing.T) {
	t.Parallel()

	facts := Registers{
		A: constant(3),
	}
	for _, data := range [][]byte{{0x95, 0x40}, {0x91, 0x40}, {0x9d, 0, 0x80}} {
		var result effects
		Transfer(&result, decode(t, data...), facts, nil)
		event := result.Memory[len(result.Memory)-1]
		assert.Equal(t, cpuanalysis.MemoryWrite, event.Kind)
		assert.False(t, event.Address.Known)
		assert.Equal(t, constant(3), event.Value)
	}

	var result effects
	Transfer(&result, decode(t, 0xea), facts, nil)
	assert.Empty(t, result.Memory)
}

func TestPartialFacts(t *testing.T) {
	t.Parallel()

	var regs Registers
	var result effects
	Transfer(&result, decode(t, 0x29, 0x0f), regs, nil) // AND #$0F
	regs = regs.After(&result)
	assert.Equal(t, knownbits.Value[uint8]{KnownZero: 0xf0}, regs.A)

	Transfer(&result, decode(t, 0x09, 0x01), regs, nil) // ORA #$01
	regs = regs.After(&result)
	Transfer(&result, decode(t, 0xf0, 0x10), regs, nil) // BEQ
	assert.Equal(t, cpuanalysis.FlowBranch, result.Flow)
	assert.Equal(t, knownbits.BitClear, result.Condition)
}

// TestMemoryRotateKeepsAccumulator checks that only the accumulator mode changes A.
// The previous code removed A for ROL and ROR in all modes.
func TestMemoryRotateKeepsAccumulator(t *testing.T) {
	t.Parallel()

	regs := Registers{
		A: constant(5),
	}
	for _, code := range []byte{0x26, 0x66} {
		var result effects
		Transfer(&result, decode(t, code, 0x40), regs, nil)
		assert.Equal(t, constant(5), regs.After(&result).A)
	}
}

func TestZeroPageIndexedReadWraps(t *testing.T) {
	t.Parallel()

	regs := Registers{
		X: constant(2),
	}
	var result effects
	Transfer(&result, decode(t, 0xb5, 0xff), regs, func(address uint16) (byte, bool) {
		return 0x34, address == 1
	})
	assert.Equal(t, constant(0x34), regs.After(&result).A)
	assert.True(t, result.Memory[0].Stable)
}

func TestDecimalModeGivesNoFacts(t *testing.T) {
	t.Parallel()

	regs := Registers{
		A: constant(9),
		P: knownbits.Value[uint8]{
			KnownZero: 1 << carryFlag,
		},
	}
	var result effects
	Transfer(&result, decode(t, 0x69, 1), regs, nil)
	assert.Equal(t, Registers{}, regs.After(&result))

	regs.P.KnownZero |= decimalMask
	Transfer(&result, decode(t, 0x69, 1), regs, nil)
	assert.Equal(t, constant(10), regs.After(&result).A)
}

func TestTransferRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	var result effects
	contradiction := Registers{
		A: knownbits.Value[uint8]{
			KnownZero: 1,
			KnownOne:  1,
		},
	}
	Transfer(&result, decode(t, 0xea), contradiction, nil)
	assert.Equal(t, cpuanalysis.InvalidInput, result.Reason)
	assert.Equal(t, Registers{}, contradiction.After(&result))

	ins := decode(t, 0xea)
	ins.Op = cpu6502.Opcodes65C02[0x80] // BRA
	Transfer(&result, ins, Registers{}, nil)
	assert.Equal(t, cpuanalysis.UnsupportedVariant, result.Reason)
	assert.False(t, result.EffectsComplete)
}

func TestJoin(t *testing.T) {
	t.Parallel()

	left := Registers{
		A: constant(1),
		X: constant(2),
		Y: constant(3),
	}
	right := Registers{
		A: constant(1),
		X: constant(3),
	}
	want := Registers{
		A: constant(1),
		X: knownbits.Value[uint8]{
			KnownZero: 0xfc,
			KnownOne:  2,
		},
	}
	assert.Equal(t, want, left.Join(right))
	assert.Equal(t, want, right.Join(left))
}

// TestAfterRejectsConflictingWrites checks that a second write cannot override the first.
func TestAfterRejectsConflictingWrites(t *testing.T) {
	t.Parallel()

	var result effects
	var regs Registers
	Transfer(&result, decode(t, 0xa9, 1), regs, nil) // LDA #1
	conflict := result.Writes[0]
	conflict.Value = constant(2)
	result.Writes = append(result.Writes, conflict)
	assert.Equal(t, Registers{}, regs.After(&result))
}

// TestUnusedStatusBits checks that a NOP cannot keep facts for bits 4 and 5.
func TestUnusedStatusBits(t *testing.T) {
	t.Parallel()

	nop := decode(t, 0xea)
	var result effects
	for _, status := range []knownbits.Value[uint8]{
		{KnownZero: 0x10},
		{KnownOne: 0x20},
	} {
		regs := Registers{
			P: status,
		}
		Transfer(&result, nop, regs, nil)
		assert.Equal(t, cpuanalysis.InvalidInput, result.Reason)
		assert.Equal(t, Registers{}, regs.Join(regs))

		Transfer(&result, nop, Registers{}, nil)
		assert.Equal(t, Registers{}, regs.After(&result))
	}

	Transfer(&result, decode(t, 0x28), Registers{}, nil) // PLP
	result.Writes[len(result.Writes)-1].Value = constant(0)
	assert.Equal(t, Registers{}, Registers{}.After(&result))
}

func TestRegisterSnapshots(t *testing.T) {
	t.Parallel()

	before := Registers{
		A: constant(1),
	}
	original := before
	var result effects
	Transfer(&result, decode(t, 0xa9, 2), before, nil) // LDA #2
	after := before.After(&result)
	assert.Equal(t, constant(2), after.A)
	assert.Equal(t, original, before)

	other := after
	merged := before.Join(after)
	assert.Equal(t, knownbits.Value[uint8]{KnownZero: 0xfc}, merged.A)
	assert.Equal(t, original, before)
	assert.Equal(t, other, after)
}
