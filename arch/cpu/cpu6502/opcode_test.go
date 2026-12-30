package cpu6502

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestOpcodeSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		opcode byte
		size   int
	}{
		{
			name:   "official implied",
			opcode: 0xea,
			size:   1,
		},
		{
			name:   "official immediate",
			opcode: 0xa9,
			size:   2,
		},
		{
			name:   "brk has no encoded operand",
			opcode: 0x00,
			size:   1,
		},
		{
			name:   "official absolute",
			opcode: 0x4c,
			size:   3,
		},
		{
			name:   "unofficial implied kil",
			opcode: 0x02,
			size:   1,
		},
		{
			name:   "unofficial zero page dcp",
			opcode: 0xc7,
			size:   2,
		},
		{
			name:   "unofficial absolute lax",
			opcode: 0xaf,
			size:   3,
		},
		{
			name:   "unofficial absolute x isc",
			opcode: 0xff,
			size:   3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.size, Opcodes[tt.opcode].Size())
		})
	}
}

func TestOpcodeSizeMatchesOpcodeInfo(t *testing.T) {
	t.Parallel()

	for b, op := range Opcodes {
		size := op.Size()
		assert.True(t, size >= 1 && size <= MaxOpcodeSize, "opcode $%02X", b)

		// An unofficial opcode can have no size in OpcodeInfo. The size of BRK
		// in OpcodeInfo includes the byte that the CPU skips.
		info := op.Instruction.Addressing[op.Addressing]
		if info.Size != 0 && op.Instruction.Name != BrkName {
			assert.Equal(t, int(info.Size), size, "opcode $%02X", b)
		}
	}
}

// TestVerifyOpcodes ensures bidirectional opcode mapping consistency for all
// opcode tables. Every table entry (table[X] -> Instruction) must resolve
// through the instruction's Addressing map. The resolved opcode is X, or an
// opcode of the same table with the same mnemonic, addressing mode, and size,
// for instructions such as NOP and KIL that have more than one opcode for one
// mode. This enables disassembly and code generation tools.
func TestVerifyOpcodes(t *testing.T) {
	t.Parallel()

	tables := map[string]*[256]Opcode{
		"NMOS":     &Opcodes,
		"WDC":      &Opcodes65C02,
		"Rockwell": &OpcodesRockwell65C02,
		"Synertek": &OpcodesSynertek65C02,
	}

	for name, table := range tables {
		for b, op := range table {
			ins := op.Instruction
			if ins == nil {
				continue
			}

			info, ok := ins.Addressing[op.Addressing]
			assert.True(t, ok, "%s 0x%02X: %s has no opcode for addressing %d", name, b, ins.Name, op.Addressing)

			resolved := table[info.Opcode]
			assert.NotNil(t, resolved.Instruction, "%s 0x%02X resolves to an empty opcode", name, b)
			assert.Equal(t, ins.Name, resolved.Instruction.Name, "%s 0x%02X resolves to 0x%02X", name, b, info.Opcode)
			assert.Equal(t, op.Addressing, resolved.Addressing, "%s 0x%02X resolves to 0x%02X", name, b, info.Opcode)
			assert.Equal(t, addressingModeSize(op.Addressing), int(info.Size), "%s 0x%02X size", name, b)
		}
	}
}

// TestOpcodeProperties validates timing constraints for all opcodes.
// Timing is in CPU cycles, typically 2-7 cycles for most 6502 instructions.
func TestOpcodeProperties(t *testing.T) {
	t.Parallel()

	for i, opcode := range Opcodes {
		if opcode.Instruction == nil {
			continue
		}
		assert.True(t, opcode.Timing > 0 && opcode.Timing <= 8,
			"Opcode 0x%02X (%s) has invalid timing: %d", i, opcode.Instruction.Name, opcode.Timing)
	}
}

// TestInstructionCoverage verifies essential 6502 instructions are present in opcode table.
func TestInstructionCoverage(t *testing.T) {
	t.Parallel()

	majorInstructions := []*Instruction{
		AdcInst, AndInst, AslInst, BccInst, BcsInst, BeqInst, BitInst, BmiInst, BneInst, BplInst, BrkInst, BvcInst, BvsInst,
		ClcInst, CldInst, CliInst, ClvInst, CmpInst, CpxInst, CpyInst, DecInst, DexInst, DeyInst, EorInst, IncInst, InxInst,
		InyInst, JmpInst, JsrInst, LdaInst, LdxInst, LdyInst, LsrInst, NopInst, OraInst, PhaInst, PhpInst, PlaInst, PlpInst,
		RolInst, RorInst, RtiInst, RtsInst, SbcInst, SecInst, SedInst, SeiInst, StaInst, StxInst, StyInst, TaxInst, TayInst,
		TsxInst, TxaInst, TxsInst, TyaInst,
	}

	for _, ins := range majorInstructions {
		found := false
		for _, opcode := range Opcodes {
			if opcode.Instruction == ins {
				found = true
				break
			}
		}
		assert.True(t, found, "Instruction %s not found in opcodes", ins.Name)
	}
}

// TestUnofficialInstructions validates undocumented opcodes are marked correctly.
func TestUnofficialInstructions(t *testing.T) {
	t.Parallel()

	unofficialCount := 0
	for _, opcode := range Opcodes {
		if opcode.Instruction != nil && opcode.Instruction.Unofficial {
			unofficialCount++
		}
	}

	assert.True(t, unofficialCount > 0, "Expected some unofficial instructions")
	assert.True(t, unofficialCount < len(Opcodes)/2, "Too many unofficial instructions")
}

func TestNMOSLegalOpcodeCountExcludesJam(t *testing.T) {
	t.Parallel()

	legal := 0
	for _, opcode := range Opcodes {
		if !opcode.Instruction.Unofficial {
			legal++
		}
		if opcode.Instruction.Name == KilName {
			assert.True(t, opcode.Instruction.Unofficial)
		}
	}
	assert.Equal(t, 151, legal)
}

func TestInstructionRegistriesCoverOpcodeTables(t *testing.T) {
	t.Parallel()

	tables := map[string][256]Opcode{
		"NMOS":     Opcodes,
		"65C02":    Opcodes65C02,
		"Rockwell": OpcodesRockwell65C02,
		"Synertek": OpcodesSynertek65C02,
	}
	for name, table := range tables {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for opcode, info := range table {
				assert.NotNil(t, info.Instruction, "opcode 0x%02x", opcode)
				assert.NotNil(t, Instructions[info.Instruction.Name], "instruction %s", info.Instruction.Name)
			}
		})
	}

	for id := OpcodeID(1); id <= OpcodeIDMax; id++ {
		assert.NotNil(t, InstructionsByID[id], "opcode ID %d (%s)", id, OpcodeIDToName[id])
	}
}

func TestOpcodeMemoryCategories(t *testing.T) {
	t.Parallel()

	assert.False(t, (Opcode{}).ReadsMemory(MemoryReadInstructions))
	assert.False(t, (Opcode{}).WritesMemory(MemoryWriteInstructions))
	assert.False(t, (Opcode{}).ReadWritesMemory(MemoryReadWriteInstructions))

	assert.True(t, Opcodes[0x6d].ReadsMemory(MemoryReadInstructions))
	assert.False(t, Opcodes[0x6d].ReadWritesMemory(MemoryReadWriteInstructions))
	assert.True(t, Opcodes[0x0e].ReadWritesMemory(MemoryReadWriteInstructions))
	assert.False(t, Opcodes[0x0a].ReadWritesMemory(MemoryReadWriteInstructions))
	assert.True(t, Opcodes65C02[0x0f].ReadsMemory(MemoryReadInstructions))
	assert.Equal(t, Bbr0.Name, Opcodes65C02[0x0f].Instruction.Name)

	// Read-modify-write instructions belong to one category only.
	for _, opcode := range []byte{0x0c, 0x1c} {
		assert.False(t, Opcodes65C02[opcode].ReadsMemory(MemoryReadInstructions), "opcode 0x%02x", opcode)
		assert.True(t, Opcodes65C02[opcode].ReadWritesMemory(MemoryReadWriteInstructions), "opcode 0x%02x", opcode)
	}
	assert.Equal(t, TsbInst.Name, Opcodes65C02[0x0c].Instruction.Name)
	assert.Equal(t, TrbInst.Name, Opcodes65C02[0x1c].Instruction.Name)
}
