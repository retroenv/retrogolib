package cpu6502

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestInstructionsForVariant(t *testing.T) {
	t.Parallel()

	nmos := InstructionsForVariant(VariantNMOS6502)
	assert.Equal(t, LdaInst, nmos[LdaName])
	assert.Equal(t, NopInst, nmos[NopName])
	_, ok := nmos[Bbr0.Name]
	assert.False(t, ok)

	wdc := InstructionsForVariant(Variant65C02)
	assert.Equal(t, Lda65C02Inst, wdc[LdaName])
	assert.Equal(t, Bbr0, wdc[Bbr0.Name])

	synertek := InstructionsForVariant(VariantSynertek65C02)
	assert.Equal(t, Lda65C02Inst, synertek[LdaName])
	_, ok = synertek[Bbr0.Name]
	assert.False(t, ok)

	assert.Nil(t, InstructionsForVariant(CPUVariant(255)))
}

func TestInstructionsForVariantReturnsIndependentMaps(t *testing.T) {
	t.Parallel()

	first := InstructionsForVariant(VariantNMOS6502)
	second := InstructionsForVariant(VariantNMOS6502)
	delete(first, LdaName)
	first[NopName] = nil

	assert.Equal(t, LdaInst, second[LdaName])
	assert.Equal(t, NopInst, second[NopName])
	assert.Equal(t, LdaInst, Instructions[LdaName])
	assert.Equal(t, NopInst, Instructions[NopName])
}

func TestInstructionIdentityRegistryIsComplete(t *testing.T) {
	t.Parallel()

	for name, instruction := range Instructions {
		id, ok := NameToOpcodeID[name]
		assert.True(t, ok, "instruction %s", name)
		assert.NotEqual(t, InvalidOpcodeID, id, "instruction %s", name)
		assert.Equal(t, name, OpcodeIDToName[id])
		assert.Equal(t, instruction, InstructionsByID[id])
	}
}

func TestInstructionAddressingMetadataHasExactSizes(t *testing.T) {
	t.Parallel()

	seen := set.New[*Instruction]()
	for _, table := range [][256]Opcode{Opcodes, Opcodes65C02, OpcodesRockwell65C02, OpcodesSynertek65C02} {
		for _, opcode := range table {
			instruction := opcode.Instruction
			if instruction == nil {
				continue
			}
			if seen.Contains(instruction) {
				continue
			}
			seen.Add(instruction)
			for addressing, info := range instruction.Addressing {
				assert.Equal(
					t,
					byte(addressingModeSize(addressing)),
					info.Size,
					"instruction %s addressing %d size %d",
					instruction.Name,
					addressing,
					info.Size,
				)
			}
		}
	}
}
