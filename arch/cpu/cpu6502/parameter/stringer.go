// Package parameter provides helpers to output instruction parameters as string compatible with specific assemblers.
package parameter

import (
	"fmt"
	"strings"

	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
)

// Assembly formats a decoded NMOS instruction. An asterisk marks unofficial opcodes.
func (c Converter) Assembly(ins cpu6502.Decoded) string {
	if ins.Op.Instruction == nil {
		return ""
	}
	operand, err := String(c, ins.Op.Addressing, ins.Operand())
	if err != nil {
		return ""
	}
	name := strings.ToUpper(ins.Op.Instruction.Name)
	if ins.Op.Instruction.Unofficial {
		name = "*" + name
	}

	if operand == "" {
		return name
	}
	return name + " " + operand
}

// Expression formats an assembler expression without interpreting it as a number.
// It returns an error if the addressing mode has no operand for the expression.
func (c Converter) Expression(mode cpu6502.AddressingMode, expression string) (string, error) {
	switch mode {
	case cpu6502.ImpliedAddressing, cpu6502.AccumulatorAddressing:
		if expression != "" {
			return "", fmt.Errorf("addressing mode %d does not accept expression %q", mode, expression)
		}
		return String(c, mode, nil)

	case cpu6502.ImmediateAddressing:
		return "#" + expression, nil
	case cpu6502.RelativeAddressing:
		return expression, nil
	default:
		return String(c, mode, expression)
	}
}

// String returns the parameters as a string that is compatible to the assembler presented by the converter.
// nolint:cyclop
func String(converter Converter, addressing cpu6502.AddressingMode, param any) (string, error) {
	switch addressing {
	case cpu6502.ImpliedAddressing:
		return "", nil
	case cpu6502.ImmediateAddressing:
		return converter.Immediate(param), nil
	case cpu6502.AccumulatorAddressing:
		return converter.Accumulator(), nil
	case cpu6502.AbsoluteAddressing:
		return converter.Absolute(param)
	case cpu6502.AbsoluteXAddressing:
		return converter.AbsoluteX(param)
	case cpu6502.AbsoluteYAddressing:
		return converter.AbsoluteY(param)
	case cpu6502.ZeroPageAddressing:
		return converter.ZeroPage(param)
	case cpu6502.ZeroPageXAddressing:
		return converter.ZeroPageX(param)
	case cpu6502.ZeroPageYAddressing:
		return converter.ZeroPageY(param)
	case cpu6502.RelativeAddressing:
		return converter.Relative(param), nil
	case cpu6502.IndirectAddressing:
		return converter.Indirect(param)
	case cpu6502.IndirectXAddressing:
		return converter.IndirectX(param)
	case cpu6502.IndirectYAddressing:
		return converter.IndirectY(param)
	default:
		return "", fmt.Errorf("unsupported addressing mode %d", addressing)
	}
}
