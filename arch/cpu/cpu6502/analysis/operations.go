package analysis

import (
	"github.com/retroenv/retrogolib/analysis/knownbits"
	cpuanalysis "github.com/retroenv/retrogolib/arch/cpu/analysis"
	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// operations contains all instructions with stable results.
var operations = map[string]func(tt *transfer){
	// Loads, stores and register transfers.
	cpu6502.LaxName: load(Accumulator, IndexX),
	cpu6502.LdaName: load(Accumulator),
	cpu6502.LdxName: load(IndexX),
	cpu6502.LdyName: load(IndexY),
	cpu6502.SaxName: sax,
	cpu6502.StaName: store(Accumulator),
	cpu6502.StxName: store(IndexX),
	cpu6502.StyName: store(IndexY),
	cpu6502.TaxName: move(Accumulator, IndexX),
	cpu6502.TayName: move(Accumulator, IndexY),
	cpu6502.TsxName: move(StackPointer, IndexX),
	cpu6502.TxaName: move(IndexX, Accumulator),
	cpu6502.TxsName: move(IndexX, StackPointer),
	cpu6502.TyaName: move(IndexY, Accumulator),

	// Increments and decrements.
	cpu6502.DecName: decrement,
	cpu6502.DexName: step(IndexX, 0xff),
	cpu6502.DeyName: step(IndexY, 0xff),
	cpu6502.IncName: increment,
	cpu6502.InxName: step(IndexX, 1),
	cpu6502.InyName: step(IndexY, 1),

	// Logic, arithmetic and comparisons.
	cpu6502.AdcName: adc,
	cpu6502.AlrName: alr,
	cpu6502.AncName: anc,
	cpu6502.AndName: and,
	cpu6502.ArrName: arr,
	cpu6502.AxsName: axs,
	cpu6502.BitName: bit,
	cpu6502.CmpName: compare(Accumulator),
	cpu6502.CpxName: compare(IndexX),
	cpu6502.CpyName: compare(IndexY),
	cpu6502.EorName: eor,
	cpu6502.LasName: las,
	cpu6502.OraName: ora,
	cpu6502.SbcName: sbc,

	// Shifts and combined read-modify-write operations.
	cpu6502.AslName: asl,
	cpu6502.DcpName: dcp,
	cpu6502.IscName: isc,
	cpu6502.LsrName: lsr,
	cpu6502.RlaName: rla,
	cpu6502.RolName: rol,
	cpu6502.RorName: ror,
	cpu6502.RraName: rra,
	cpu6502.SloName: slo,
	cpu6502.SreName: sre,

	// Status flags and stack.
	cpu6502.ClcName: assign(carryFlag, knownbits.BitClear),
	cpu6502.CldName: assign(decimalFlag, knownbits.BitClear),
	cpu6502.CliName: assign(interruptFlag, knownbits.BitClear),
	cpu6502.ClvName: assign(overflowFlag, knownbits.BitClear),
	cpu6502.PhaName: pha,
	cpu6502.PhpName: php,
	cpu6502.PlaName: pla,
	cpu6502.PlpName: plp,
	cpu6502.SecName: assign(carryFlag, knownbits.BitSet),
	cpu6502.SedName: assign(decimalFlag, knownbits.BitSet),
	cpu6502.SeiName: assign(interruptFlag, knownbits.BitSet),

	// Control flow.
	cpu6502.BccName: branch(carryFlag, knownbits.BitClear),
	cpu6502.BcsName: branch(carryFlag, knownbits.BitSet),
	cpu6502.BeqName: branch(zeroFlag, knownbits.BitSet),
	cpu6502.BmiName: branch(negativeFlag, knownbits.BitSet),
	cpu6502.BneName: branch(zeroFlag, knownbits.BitClear),
	cpu6502.BplName: branch(negativeFlag, knownbits.BitClear),
	cpu6502.BrkName: brk,
	cpu6502.BvcName: branch(overflowFlag, knownbits.BitClear),
	cpu6502.BvsName: branch(overflowFlag, knownbits.BitSet),
	cpu6502.JmpName: jmp,
	cpu6502.JsrName: jsr,
	cpu6502.KilName: kil,
	cpu6502.NopName: nop,
	cpu6502.RtiName: rti,
	cpu6502.RtsName: rts,
}

func (tt *transfer) addMemory(delta byte) knownbits.Value[uint8] {
	return tt.modify(func(value knownbits.Value[uint8]) knownbits.Value[uint8] {
		return offset(value, delta)
	})
}

func (tt *transfer) setAccumulator(value knownbits.Value[uint8]) {
	tt.setRegister(Accumulator, value)
	tt.setZN(value)
}

func (tt *transfer) andAccumulator(value knownbits.Value[uint8]) knownbits.Value[uint8] {
	result, _ := knownbits.And(registerWidth, tt.register(Accumulator), value)

	return result
}

func (tt *transfer) orAccumulator(value knownbits.Value[uint8]) {
	result, _ := knownbits.Or(registerWidth, tt.register(Accumulator), value)
	tt.setAccumulator(result)
}

func (tt *transfer) xorAccumulator(value knownbits.Value[uint8]) {
	result, _ := knownbits.Xor(registerWidth, tt.register(Accumulator), value)
	tt.setAccumulator(result)
}

// subtractAccumulator uses A - M - (1 - C) = A + ^M + C.
func (tt *transfer) subtractAccumulator(value knownbits.Value[uint8]) {
	complement, _ := knownbits.Not(registerWidth, value)
	tt.addAccumulator(complement, tt.flag(carryFlag))
}

// addAccumulator gives no facts if the CPU can correct the result for decimal mode.
func (tt *transfer) addAccumulator(value knownbits.Value[uint8], carry knownbits.Bit) {
	var sum knownbits.AddResult[uint8]
	accumulator := tt.register(Accumulator)
	if tt.flag(decimalFlag) == knownbits.BitClear {
		sum, _ = knownbits.Add(registerWidth, accumulator, value, carry)
	}

	tt.setAccumulator(sum.Value)
	tt.setFlag(carryFlag, sum.CarryOut)
	tt.setFlag(overflowFlag, sum.SignedOverflow)
}

// difference subtracts without a borrow input and sets carry if there is no borrow.
func (tt *transfer) difference(left, right knownbits.Value[uint8]) knownbits.Value[uint8] {
	complement, _ := knownbits.Not(registerWidth, right)
	sum, _ := knownbits.Add(registerWidth, left, complement, knownbits.BitSet)
	tt.setFlag(carryFlag, sum.CarryOut)

	return sum.Value
}

func (tt *transfer) shiftLeft(input knownbits.Bit) knownbits.Value[uint8] {
	return tt.modify(func(value knownbits.Value[uint8]) knownbits.Value[uint8] {
		result, carry, _ := knownbits.RotateLeftCarry(registerWidth, value, input)
		tt.setFlag(carryFlag, carry)

		return result
	})
}

func (tt *transfer) shiftRight(input knownbits.Bit) knownbits.Value[uint8] {
	return tt.modify(func(value knownbits.Value[uint8]) knownbits.Value[uint8] {
		result, carry, _ := knownbits.RotateRightCarry(registerWidth, value, input)
		tt.setFlag(carryFlag, carry)

		return result
	})
}

// pushedStatus returns the status byte of PHP and BRK. Bits 4 and 5 are set.
func (tt *transfer) pushedStatus() knownbits.Value[uint8] {
	status := tt.register(Status)
	status.KnownZero &^= statusUnused
	status.KnownOne |= statusUnused

	return status
}

// pullStatus pulls the status and all bytes that follow it.
func (tt *transfer) pullStatus(count int) {
	status := tt.pull(count)
	status.KnownZero &^= statusUnused
	status.KnownOne &^= statusUnused
	tt.setRegister(Status, status)
}

func load(resources ...Resource) func(tt *transfer) {
	return func(tt *transfer) {
		value := tt.operand()
		for _, resource := range resources {
			tt.setRegister(resource, value)
		}

		tt.setZN(value)
	}
}

func store(resource Resource) func(tt *transfer) {
	return func(tt *transfer) {
		tt.writeMemory(tt.address(), tt.register(resource))
	}
}

func sax(tt *transfer) {
	value, _ := knownbits.And(registerWidth, tt.register(Accumulator), tt.register(IndexX))
	tt.writeMemory(tt.address(), value)
}

// move copies a register. TXS does not change the flags.
func move(source, destination Resource) func(tt *transfer) {
	return func(tt *transfer) {
		value := tt.register(source)
		tt.setRegister(destination, value)
		tt.result.Copies = append(tt.result.Copies, cpuanalysis.Copy[Resource]{
			Source:      registerView(source),
			Destination: registerView(destination),
		})

		if destination != StackPointer {
			tt.setZN(value)
		}
	}
}

func step(resource Resource, delta byte) func(tt *transfer) {
	return func(tt *transfer) {
		value := offset(tt.register(resource), delta)
		tt.setRegister(resource, value)
		tt.setZN(value)
	}
}

func increment(tt *transfer) {
	tt.setZN(tt.addMemory(1))
}

func decrement(tt *transfer) {
	tt.setZN(tt.addMemory(0xff))
}

func and(tt *transfer) {
	tt.setAccumulator(tt.andAccumulator(tt.operand()))
}

func ora(tt *transfer) {
	tt.orAccumulator(tt.operand())
}

func eor(tt *transfer) {
	tt.xorAccumulator(tt.operand())
}

func adc(tt *transfer) {
	tt.addAccumulator(tt.operand(), tt.flag(carryFlag))
}

func sbc(tt *transfer) {
	tt.subtractAccumulator(tt.operand())
}

func compare(resource Resource) func(tt *transfer) {
	return func(tt *transfer) {
		tt.setZN(tt.difference(tt.register(resource), tt.operand()))
	}
}

func bit(tt *transfer) {
	value := tt.operand()
	zero, _ := knownbits.Zero(registerWidth, tt.andAccumulator(value))
	negative, _ := knownbits.TestBit(registerWidth, value, negativeFlag)
	overflow, _ := knownbits.TestBit(registerWidth, value, overflowFlag)
	tt.setFlag(zeroFlag, zero)
	tt.setFlag(negativeFlag, negative)
	tt.setFlag(overflowFlag, overflow)
}

func anc(tt *transfer) {
	value := tt.andAccumulator(tt.operand())
	negative, _ := knownbits.Sign(registerWidth, value)
	tt.setAccumulator(value)
	tt.setFlag(carryFlag, negative)
}

func alr(tt *transfer) {
	value := tt.andAccumulator(tt.operand())
	result, carry, _ := knownbits.RotateRightCarry(registerWidth, value, knownbits.BitClear)
	tt.setAccumulator(result)
	tt.setFlag(carryFlag, carry)
}

// arr sets carry and overflow from bits 6 and 5 of the result in binary mode.
func arr(tt *transfer) {
	value := tt.andAccumulator(tt.operand())
	result, _, _ := knownbits.RotateRightCarry(registerWidth, value, tt.flag(carryFlag))
	if tt.flag(decimalFlag) != knownbits.BitClear {
		result = knownbits.Value[uint8]{}
	}

	// The exclusive OR of a value and its shifted copy puts bit 6 ^ bit 5 in bit 6.
	shifted, _ := knownbits.ShiftLeft(registerWidth, result, 1)
	exclusive, _ := knownbits.Xor(registerWidth, result, shifted)
	carry, _ := knownbits.TestBit(registerWidth, result, 6)
	overflow, _ := knownbits.TestBit(registerWidth, exclusive, 6)
	tt.setAccumulator(result)
	tt.setFlag(carryFlag, carry)
	tt.setFlag(overflowFlag, overflow)
}

func axs(tt *transfer) {
	value := tt.difference(tt.andAccumulator(tt.register(IndexX)), tt.operand())
	tt.setRegister(IndexX, value)
	tt.setZN(value)
}

func las(tt *transfer) {
	value, _ := knownbits.And(registerWidth, tt.operand(), tt.register(StackPointer))
	tt.setAccumulator(value)
	tt.setRegister(IndexX, value)
	tt.setRegister(StackPointer, value)
}

func asl(tt *transfer) {
	tt.setZN(tt.shiftLeft(knownbits.BitClear))
}

func lsr(tt *transfer) {
	tt.setZN(tt.shiftRight(knownbits.BitClear))
}

func rol(tt *transfer) {
	tt.setZN(tt.shiftLeft(tt.flag(carryFlag)))
}

func ror(tt *transfer) {
	tt.setZN(tt.shiftRight(tt.flag(carryFlag)))
}

func slo(tt *transfer) {
	tt.orAccumulator(tt.shiftLeft(knownbits.BitClear))
}

func rla(tt *transfer) {
	tt.setAccumulator(tt.andAccumulator(tt.shiftLeft(tt.flag(carryFlag))))
}

func sre(tt *transfer) {
	tt.xorAccumulator(tt.shiftRight(knownbits.BitClear))
}

// rra adds with the carry of the rotation. Only the addition sets the final carry.
func rra(tt *transfer) {
	var carry knownbits.Bit
	input := tt.flag(carryFlag)
	value := tt.modify(func(value knownbits.Value[uint8]) knownbits.Value[uint8] {
		value, carry, _ = knownbits.RotateRightCarry(registerWidth, value, input)

		return value
	})
	tt.addAccumulator(value, carry)
}

func dcp(tt *transfer) {
	tt.setZN(tt.difference(tt.register(Accumulator), tt.addMemory(0xff)))
}

func isc(tt *transfer) {
	tt.subtractAccumulator(tt.addMemory(1))
}

func assign(flag knownbits.Width, value knownbits.Bit) func(tt *transfer) {
	return func(tt *transfer) {
		tt.setFlag(flag, value)
	}
}

func pha(tt *transfer) {
	tt.push(tt.register(Accumulator))
}

func php(tt *transfer) {
	tt.push(tt.pushedStatus())
}

func pla(tt *transfer) {
	tt.setAccumulator(tt.pull(1))
}

func plp(tt *transfer) {
	tt.pullStatus(1)
}

func branch(flag knownbits.Width, taken knownbits.Bit) func(tt *transfer) {
	return func(tt *transfer) {
		tt.result.Flow = cpuanalysis.FlowBranch

		switch tt.flag(flag) {
		case knownbits.BitUnknown:
			tt.result.Condition = knownbits.BitUnknown
		case taken:
			tt.result.Condition = knownbits.BitSet
		default:
			tt.result.Condition = knownbits.BitClear
		}
	}
}

func jmp(tt *transfer) {
	tt.result.Flow = cpuanalysis.FlowJump
	if tt.ins.Op.Addressing == cpu6502.IndirectAddressing {
		pointer := tt.ins.Word()
		tt.readPointer(pointer, cpu6502.NextInPage(pointer))
	}
}

// jsr pushes the address of its last byte.
func jsr(tt *transfer) {
	tt.result.Flow = cpuanalysis.FlowCall
	address := tt.ins.Following() - 1
	tt.push(constant(byte(address>>8)), constant(byte(address)))
}

func rts(tt *transfer) {
	tt.result.Flow = cpuanalysis.FlowReturn
	tt.pull(2)
}

func rti(tt *transfer) {
	tt.result.Flow = cpuanalysis.FlowReturn
	tt.pullStatus(3)
}

// brk pushes the address after its padding byte. The handler is not included.
func brk(tt *transfer) {
	tt.result.Flow = cpuanalysis.FlowTrap
	address := tt.ins.Address + 2
	tt.push(constant(byte(address>>8)), constant(byte(address)), tt.pushedStatus())
	tt.setFlag(interruptFlag, knownbits.BitSet)
	tt.readPointer(cpu6502.IrqAddress, cpu6502.IrqAddress+1)
}

func kil(tt *transfer) {
	tt.result.Flow = cpuanalysis.FlowStop
}

func nop(tt *transfer) {
	switch tt.ins.Op.Addressing {
	case cpu6502.ImpliedAddressing, cpu6502.ImmediateAddressing:
	default:
		tt.operand()
	}
}
