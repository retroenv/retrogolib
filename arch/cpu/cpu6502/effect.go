package cpu6502

import "fmt"

// Registers supplies the operand registers and processor status.
type Registers struct{ A, X, Y, P, SP byte }

// Effect describes a logical operation or comparison. Other operations return an empty string.
func (ins Decoded) Effect(regs Registers, value byte) string {
	switch ins.Op.Instruction {
	case AndInst:
		return fmt.Sprintf("$%02X & $%02X = $%02X", regs.A, value, regs.A&value)
	case OraInst:
		return fmt.Sprintf("$%02X | $%02X = $%02X", regs.A, value, regs.A|value)
	case EorInst:
		return fmt.Sprintf("$%02X ^ $%02X = $%02X", regs.A, value, regs.A^value)
	case CmpInst:
		return comparison("A", regs.A, value)
	case CpxInst:
		return comparison("X", regs.X, value)
	case CpyInst:
		return comparison("Y", regs.Y, value)
	}

	return ""
}

// WriteValue calculates the byte that a store or a read-modify-write operation
// writes. The value is the operand before the operation. It is the accumulator
// for shifts in accumulator mode. The function returns false for SHA, SHX, SHY
// and TAS because their result also depends on the address.
func (ins Decoded) WriteValue(regs Registers, value byte) (byte, bool) {
	switch ins.Op.Instruction {
	case StaInst:
		return regs.A, true
	case StxInst:
		return regs.X, true
	case StyInst:
		return regs.Y, true
	case SaxInst:
		return regs.A & regs.X, true
	case IncInst, IscInst:
		return value + 1, true
	case DecInst, DcpInst:
		return value - 1, true
	case AslInst, SloInst:
		return value << 1, true
	case LsrInst, SreInst:
		return value >> 1, true
	case RolInst, RlaInst:
		return value<<1 | regs.P&1, true
	case RorInst, RraInst:
		return value>>1 | regs.P<<7, true
	}

	return 0, false
}

func comparison(name string, reg, value byte) string {
	relation := "="
	switch {
	case reg < value:
		relation = "<"
	case reg > value:
		relation = ">"
	}

	return fmt.Sprintf("%s $%02X %s $%02X", name, reg, relation, value)
}
