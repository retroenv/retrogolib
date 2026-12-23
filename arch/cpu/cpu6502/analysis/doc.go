// Package analysis calculates register facts and local effects of NMOS 6502 instructions.
//
// Transfer writes the effects of one instruction to a record from the package
// arch/cpu/analysis. Registers.After applies the register writes of that record.
// Known bits come from the package analysis/knownbits. Thus AND #$0F clears the
// high four bits, even if the accumulator is unknown.
//
// Each memory access is an event. An access through an unknown index or pointer
// has an event with an unknown address. Use a conservative memory update for it.
//
// ADC, SBC, RRA, ISC and ARR give facts only if the decimal flag is known to be
// clear. This rule is correct for CPUs with and without decimal mode.
//
// ANE, LXA, SHA, SHX, SHY and TAS have unstable results. Transfer reports them
// as unsupported with incomplete effects.
package analysis
