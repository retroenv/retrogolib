package cpu6502

import (
	"errors"
	"fmt"
	"testing"

	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

// TestParamFuncChecksParameters calls the ParamFunc of each instruction in
// all opcode tables without parameters and with a parameter of an incorrect
// type. Each call must return an error and must not cause a panic. Without
// parameters, an instruction with accumulator addressing uses the
// accumulator, thus it does not return an error. NOP does not use its operand,
// thus it returns no error.
func TestParamFuncChecksParameters(t *testing.T) {
	type invalidParam struct{}

	instructions := set.New[*Instruction]()
	for _, table := range [][256]Opcode{Opcodes, Opcodes65C02, OpcodesRockwell65C02, OpcodesSynertek65C02} {
		for _, op := range table {
			if op.Instruction != nil && op.Instruction.ParamFunc != nil {
				instructions.Add(op.Instruction)
			}
		}
	}
	assert.True(t, len(instructions) > 50)

	for ins := range instructions {
		memory, err := NewMemory(&ssSparseMemory{data: map[uint16]uint8{}})
		assert.NoError(t, err)
		cpu := newTestCPU(t, memory)

		ignoresOperand := ins.Name == NopName
		err, panicked := callParamFunc(ins, cpu)
		assert.False(t, panicked, "%s without parameters: %v", ins.Name, err)
		if !ins.HasAddressing(AccumulatorAddressing) && !ignoresOperand {
			assert.True(t, errors.Is(err, ErrMissingParameter), "%s: %v", ins.Name, err)
		}

		err, panicked = callParamFunc(ins, cpu, invalidParam{})
		assert.False(t, panicked, "%s with an invalid parameter: %v", ins.Name, err)
		if !ignoresOperand {
			assert.Error(t, err, ins.Name)
		}
	}
}

// callParamFunc calls the ParamFunc of the instruction. It reports a panic
// instead of an error.
//
//nolint:revive // The panic flag follows the error to show the two results.
func callParamFunc(ins *Instruction, cpu *CPU, params ...any) (err error, panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
			panicked = true
		}
	}()

	return ins.ParamFunc(cpu, params...), false
}
