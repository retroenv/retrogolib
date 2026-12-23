package analysis

import (
	"github.com/retroenv/retrogolib/analysis/knownbits"
	cpuanalysis "github.com/retroenv/retrogolib/arch/cpu/analysis"
)

const registerWidth knownbits.Width = 8

// Resource identifies an 8-bit CPU register.
type Resource uint8

const (
	Accumulator Resource = iota
	IndexX
	IndexY
	StackPointer
	Status // Bits 4 and 5 have no storage in the CPU and stay unknown.
)

// Registers holds the bits that are known on a single path. Its zero value is unknown.
type Registers struct {
	A  knownbits.Value[uint8]
	X  knownbits.Value[uint8]
	Y  knownbits.Value[uint8]
	SP knownbits.Value[uint8]
	P  knownbits.Value[uint8]
}

// Join merges the registers of two paths and keeps only the facts of both paths.
// It returns no facts if either input is invalid.
func (regs Registers) Join(right Registers) Registers {
	if !regs.valid() || !right.valid() {
		return Registers{}
	}

	regs.A, _ = knownbits.Join(registerWidth, regs.A, right.A)
	regs.X, _ = knownbits.Join(registerWidth, regs.X, right.X)
	regs.Y, _ = knownbits.Join(registerWidth, regs.Y, right.Y)
	regs.SP, _ = knownbits.Join(registerWidth, regs.SP, right.SP)
	regs.P, _ = knownbits.Join(registerWidth, regs.P, right.P)

	return regs
}

// After returns the registers after the instruction that produced the effects.
// It returns no facts if the effects are incomplete or invalid.
func (regs Registers) After(effects *cpuanalysis.Result[Resource, uint8, Address]) Registers {
	if effects == nil || !effects.EffectsComplete || !effects.Valid(resourceWidth) || !regs.valid() {
		return Registers{}
	}

	for _, write := range effects.Writes {
		register := regs.register(write.View.Storage)
		value, valid := cpuanalysis.Apply(registerWidth, *register, write)
		if !valid {
			return Registers{}
		}
		*register = value
	}

	if !regs.valid() {
		return Registers{}
	}

	return regs
}

// register returns the storage of a resource, or nil for an unknown resource.
func (regs *Registers) register(resource Resource) *knownbits.Value[uint8] {
	switch resource {
	case Accumulator:
		return &regs.A
	case IndexX:
		return &regs.X
	case IndexY:
		return &regs.Y
	case StackPointer:
		return &regs.SP
	case Status:
		return &regs.P
	default:
		return nil
	}
}

func (regs Registers) valid() bool {
	return regs.A.Valid(registerWidth) && regs.X.Valid(registerWidth) && regs.Y.Valid(registerWidth) &&
		regs.SP.Valid(registerWidth) && regs.P.Valid(registerWidth) &&
		(regs.P.KnownZero|regs.P.KnownOne)&statusUnused == 0
}

func resourceWidth(resource Resource) knownbits.Width {
	if resource > Status {
		return 0
	}

	return registerWidth
}
