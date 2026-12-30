// This file contains the Synertek 65C02 opcode table.
//
// The Synertek 65C02 implements the core 65C02 instruction set but does NOT
// include the Rockwell extensions (RMB/SMB/BBR/BBS). Those opcodes are treated
// as NOPs of the same byte length: 2-byte for RMBx/SMBx, 3-byte for BBRx/BBSx.
// These NOPs take 3 cycles when the high nibble of the opcode is even and
// 4 cycles when it is odd. The cycle counts come from the SingleStepTests 65x02
// corpus.

package cpu6502

// OpcodesRockwell65C02 is the opcode table for the Rockwell R65C02 variant.
// Identical to Opcodes65C02 except that the WDC opcodes WAI (0xcb) and STP
// (0xdb) are NOPs. The SingleStepTests 65x02 corpus gives 1 byte and 2 cycles
// for the NOP at 0xcb, and 2 bytes and 4 cycles for the NOP at 0xdb.
var OpcodesRockwell65C02 = func() [256]Opcode {
	table := Opcodes65C02
	table[0xcb] = Opcode{
		Instruction: Nop65C02Inst,
		Addressing:  ImpliedAddressing,
		Timing:      2,
	}
	table[0xdb] = Opcode{
		Instruction: Nop65C02Inst,
		Addressing:  ImmediateAddressing,
		Timing:      4,
	}

	return table
}()

// NopSynertekInst is the NOP that the Synertek 65C02 executes for the opcodes of
// the Rockwell bit instructions. The other 65C02 variants execute these opcodes
// as RMB, SMB, BBR, and BBS. Thus the reverse mapping is not in Nop65C02Inst.
var NopSynertekInst = &Instruction{
	Name: NopName,
	Addressing: map[AddressingMode]OpcodeInfo{
		ZeroPageAddressing:         {Opcode: 0x07, Size: 2},
		ZeroPageRelativeAddressing: {Opcode: 0x0f, Size: 3},
	},
	NoParamFunc: nop,
}

// OpcodesSynertek65C02 is the opcode table for the Synertek 65C02 variant.
// Identical to OpcodesRockwell65C02 except that the 32 Rockwell
// bit-manipulation opcodes are replaced with size-matched NOPs.
var OpcodesSynertek65C02 = func() [256]Opcode {
	table := OpcodesRockwell65C02

	// RMB0-7: opcodes 0x07, 0x17, 0x27, 0x37, 0x47, 0x57, 0x67, 0x77 (2-byte NOPs)
	// SMB0-7: opcodes 0x87, 0x97, 0xa7, 0xb7, 0xc7, 0xd7, 0xe7, 0xf7 (2-byte NOPs)
	for _, op := range []uint8{0x07, 0x17, 0x27, 0x37, 0x47, 0x57, 0x67, 0x77,
		0x87, 0x97, 0xa7, 0xb7, 0xc7, 0xd7, 0xe7, 0xf7} {
		table[op] = Opcode{
			Instruction: NopSynertekInst,
			Addressing:  ZeroPageAddressing,
			Timing:      3,
		}
	}

	// BBR0-7: opcodes 0x0f, 0x1f, 0x2f, 0x3f, 0x4f, 0x5f, 0x6f, 0x7f (3-byte NOPs)
	// BBS0-7: opcodes 0x8f, 0x9f, 0xaf, 0xbf, 0xcf, 0xdf, 0xef, 0xff (3-byte NOPs)
	for _, op := range []uint8{0x0f, 0x1f, 0x2f, 0x3f, 0x4f, 0x5f, 0x6f, 0x7f,
		0x8f, 0x9f, 0xaf, 0xbf, 0xcf, 0xdf, 0xef, 0xff} {
		table[op] = Opcode{
			Instruction: NopSynertekInst,
			Addressing:  ZeroPageRelativeAddressing,
			Timing:      3,
		}
	}

	for opcode := 0x17; opcode <= 0xf7; opcode += 0x20 {
		table[opcode].Timing = 4
		table[opcode+0x08].Timing = 4
	}

	return table
}()
