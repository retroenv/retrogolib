// Package nes provides support for the Nintendo Entertainment System (NES).
package nes

const (
	// CodeBaseAddress defines the start address of code for the NES.
	CodeBaseAddress = 0x8000

	// IORegisterStartAddress defines the start address of the I/O registers in the NES.
	IORegisterStartAddress = 0x4000

	// IORegisterEndAddress defines the address of the last I/O registers in the NES.
	IORegisterEndAddress = 0x401F

	// NameTableCount defines the number of name tables in the NES.
	NameTableCount = 4

	// NameTableSize defines the size of a name table in bytes.
	NameTableSize = 0x400

	// NameTableStart is the first PPU address of the nametables.
	NameTableStart = 0x2000

	// NTSCCPUClockNumerator is the numerator of the nominal NTSC CPU clock rate in Hz.
	// The Ricoh 2A03 divides the 236,250,000/11 Hz master clock by 12.
	// https://www.manfreda.org/2a03-synthesizer/2a03-technical-reference
	NTSCCPUClockNumerator = 19_687_500

	// NTSCCPUClockDenominator is the denominator of the nominal NTSC CPU clock rate in Hz.
	NTSCCPUClockDenominator = 11

	// PALCPUClockNumerator is the numerator of the nominal PAL NES CPU clock rate in Hz.
	// The Ricoh 2A07 divides the 26,601,712.5 Hz master clock by 16.
	// https://www.nesdev.org/wiki/Cycle_reference_chart#Clock_rates
	PALCPUClockNumerator = 53_203_425

	// PALCPUClockDenominator is the denominator of the nominal PAL NES CPU clock rate in Hz.
	PALCPUClockDenominator = 32

	// PaletteSize defines the size of the NES palette in bytes.
	PaletteSize = 32

	// PatternTableEndExclusive is the first PPU address after the pattern tables.
	PatternTableEndExclusive = 0x2000

	// PPUAddressMask selects the 14 address bits of the PPU.
	PPUAddressMask = 0x3FFF

	// RAMEndAddress defines the end address of RAM in the NES.
	RAMEndAddress = 0x07FF
)
