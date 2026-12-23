package analysis

import (
	"slices"

	"github.com/retroenv/retrogolib/analysis/knownbits"
	cpuanalysis "github.com/retroenv/retrogolib/arch/cpu/analysis"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// Bit offsets in the status register.
const (
	carryFlag     knownbits.Width = 0
	zeroFlag      knownbits.Width = 1
	interruptFlag knownbits.Width = 2
	decimalFlag   knownbits.Width = 3
	overflowFlag  knownbits.Width = 6
	negativeFlag  knownbits.Width = 7

	// statusUnused selects the status bits that only exist in a pushed byte.
	statusUnused = 0b0011_0000
)

// Address is a CPU address. Its zero value is unknown.
type Address struct {
	Value uint16
	Known bool
}

// Reader returns a byte that cannot change while the facts are in use.
// It returns false for all other addresses.
type Reader func(address uint16) (byte, bool)

// Transfer writes the effects of one NMOS 6502 instruction to the result.
// It reuses the storage of the result. A nil reader supplies no memory facts.
func Transfer(result *cpuanalysis.Result[Resource, uint8, Address], ins cpu6502.Decoded, before Registers,
	read Reader) {

	result.Reset()

	switch {
	case !before.valid():
		result.Reason = cpuanalysis.InvalidInput
		return

	case ins.Op != cpu6502.Opcodes[ins.Data[0]]:
		result.Reason = cpuanalysis.UnsupportedVariant
		return
	}

	apply, supported := operations[ins.Op.Instruction.Name]
	if !supported {
		result.Reason = cpuanalysis.UnsupportedOpcode
		return
	}

	result.Reason = cpuanalysis.Supported
	result.EffectsComplete = true
	result.Flow = cpuanalysis.FlowNext

	apply(&transfer{
		before: before,
		ins:    ins,
		read:   read,
		result: result,
	})
}

// transfer records the accesses of one instruction. Registers always come from
// the input snapshot. An operation writes each register or flag only once.
type transfer struct {
	before Registers
	ins    cpu6502.Decoded
	read   Reader
	result *cpuanalysis.Result[Resource, uint8, Address]
}

func (tt *transfer) register(resource Resource) knownbits.Value[uint8] {
	tt.addRead(registerView(resource))

	return *tt.before.register(resource)
}

func (tt *transfer) setRegister(resource Resource, value knownbits.Value[uint8]) {
	tt.result.Writes = append(tt.result.Writes, cpuanalysis.Write[Resource, uint8]{
		View:  registerView(resource),
		Value: value,
		Rule:  cpuanalysis.Replace,
	})
}

func (tt *transfer) flag(flag knownbits.Width) knownbits.Bit {
	tt.addRead(flagView(flag))
	bit, _ := knownbits.TestBit(registerWidth, tt.before.P, flag)

	return bit
}

func (tt *transfer) setFlag(flag knownbits.Width, bit knownbits.Bit) {
	var value knownbits.Value[uint8]
	switch bit {
	case knownbits.BitClear:
		value.KnownZero = 1
	case knownbits.BitSet:
		value.KnownOne = 1
	}

	tt.result.Writes = append(tt.result.Writes, cpuanalysis.Write[Resource, uint8]{
		View:  flagView(flag),
		Value: value,
		Rule:  cpuanalysis.Preserve,
	})
}

func (tt *transfer) setZN(value knownbits.Value[uint8]) {
	zero, _ := knownbits.Zero(registerWidth, value)
	negative, _ := knownbits.Sign(registerWidth, value)
	tt.setFlag(zeroFlag, zero)
	tt.setFlag(negativeFlag, negative)
}

func (tt *transfer) addRead(view cpuanalysis.View[Resource]) {
	if !slices.Contains(tt.result.Reads, view) {
		tt.result.Reads = append(tt.result.Reads, view)
	}
}

// operand returns the immediate value or reads the memory operand.
func (tt *transfer) operand() knownbits.Value[uint8] {
	if tt.ins.Op.Addressing == cpu6502.ImmediateAddressing {
		return constant(tt.ins.Data[1])
	}

	return tt.readMemory(tt.address())
}

// address resolves the memory operand and records the index and pointer reads.
func (tt *transfer) address() Address {
	var index cpu6502.Registers
	known := true

	switch tt.ins.Op.Addressing {
	case cpu6502.ZeroPageXAddressing, cpu6502.AbsoluteXAddressing:
		index.X, known = tt.register(IndexX).Constant(registerWidth)

	case cpu6502.IndirectXAddressing:
		index.X, known = tt.register(IndexX).Constant(registerWidth)
		if !known {
			tt.readMemory(Address{})
			tt.readMemory(Address{})
			return Address{}
		}

	case cpu6502.ZeroPageYAddressing, cpu6502.AbsoluteYAddressing, cpu6502.IndirectYAddressing:
		index.Y, known = tt.register(IndexY).Constant(registerWidth)
	}

	address, resolved := tt.ins.EffectiveAddress(index, tt.readPointer)
	if !known || !resolved {
		return Address{}
	}

	return knownAddress(address)
}

func (tt *transfer) readPointer(low, high uint16) (uint16, bool) {
	lowByte, lowKnown := tt.readMemory(knownAddress(low)).Constant(registerWidth)
	highByte, highKnown := tt.readMemory(knownAddress(high)).Constant(registerWidth)

	return uint16(lowByte) | uint16(highByte)<<8, lowKnown && highKnown
}

func (tt *transfer) readMemory(address Address) knownbits.Value[uint8] {
	event := cpuanalysis.MemoryEvent[uint8, Address]{
		Address: address,
		Bytes:   1,
		Kind:    cpuanalysis.MemoryRead,
	}
	if address.Known && tt.read != nil {
		if value, stable := tt.read(address.Value); stable {
			event.Value = constant(value)
			event.Stable = true
		}
	}

	tt.result.Memory = append(tt.result.Memory, event)

	return event.Value
}

func (tt *transfer) writeMemory(address Address, value knownbits.Value[uint8]) {
	tt.result.Memory = append(tt.result.Memory, cpuanalysis.MemoryEvent[uint8, Address]{
		Address: address,
		Bytes:   1,
		Kind:    cpuanalysis.MemoryWrite,
		Value:   value,
	})
}

// modify changes the accumulator or the memory operand and returns the new value.
func (tt *transfer) modify(change func(knownbits.Value[uint8]) knownbits.Value[uint8]) knownbits.Value[uint8] {
	if tt.ins.Op.Addressing == cpu6502.AccumulatorAddressing {
		value := change(tt.register(Accumulator))
		tt.setRegister(Accumulator, value)

		return value
	}

	address := tt.address()
	value := change(tt.readMemory(address))
	tt.writeMemory(address, value)

	return value
}

// push stores the values in order below the stack pointer.
func (tt *transfer) push(values ...knownbits.Value[uint8]) {
	pointer := tt.register(StackPointer)

	for _, value := range values {
		tt.writeMemory(stackAddress(pointer), value)
		pointer = offset(pointer, 0xff)
	}

	tt.setRegister(StackPointer, pointer)
}

// pull reads one or more bytes and returns the first byte.
func (tt *transfer) pull(count int) knownbits.Value[uint8] {
	var first knownbits.Value[uint8]
	pointer := tt.register(StackPointer)

	for index := range count {
		pointer = offset(pointer, 1)
		value := tt.readMemory(stackAddress(pointer))
		if index == 0 {
			first = value
		}
	}

	tt.setRegister(StackPointer, pointer)

	return first
}

func registerView(resource Resource) cpuanalysis.View[Resource] {
	return cpuanalysis.View[Resource]{
		Storage: resource,
		Bits:    registerWidth,
	}
}

func flagView(flag knownbits.Width) cpuanalysis.View[Resource] {
	return cpuanalysis.View[Resource]{
		Storage: Status,
		Offset:  flag,
		Bits:    1,
	}
}

func constant(value byte) knownbits.Value[uint8] {
	return knownbits.Value[uint8]{
		KnownZero: ^value,
		KnownOne:  value,
	}
}

// offset adds a constant modulo 256.
func offset(value knownbits.Value[uint8], delta byte) knownbits.Value[uint8] {
	sum, _ := knownbits.Add(registerWidth, value, constant(delta), knownbits.BitClear)

	return sum.Value
}

func knownAddress(address uint16) Address {
	return Address{
		Value: address,
		Known: true,
	}
}

func stackAddress(pointer knownbits.Value[uint8]) Address {
	value, known := pointer.Constant(registerWidth)
	if !known {
		return Address{}
	}

	return knownAddress(cpu6502.StackBase + uint16(value))
}
