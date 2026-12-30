package chip8

import (
	"maps"
	"slices"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

// TestVerifyOpcodes ensures bidirectional opcode mapping consistency.
// Every opcode in the lookup table (Opcodes[X] -> Instruction) must have a
// reverse mapping in the instruction's Addressing map (Instruction -> X), and
// every Addressing entry must be in the lookup table.
// This enables disassembly and code generation tools.
func TestVerifyOpcodes(t *testing.T) {
	t.Parallel()

	for nibble, opcodes := range Opcodes {
		for _, opcode := range opcodes {
			info := opcode.Info
			assert.Equal(t, nibble, int(info.Value>>12), "opcode %04X is in the wrong group", info.Value)
			assert.Equal(t, info.Value, info.Value&info.Mask, "opcode %04X has bits outside its mask", info.Value)

			reverse := slices.Collect(maps.Values(opcode.Instruction.Addressing))
			assert.True(t, slices.Contains(reverse, info),
				"opcode %04X has no reverse mapping in instruction %s", info.Value, opcode.Instruction.Name)
		}
	}

	for name, ins := range Instructions {
		for mode, info := range ins.Addressing {
			forward := Opcode{
				Info:        info,
				Instruction: ins,
			}
			assert.True(t, slices.Contains(Opcodes[info.Value>>12], forward),
				"instruction %s with addressing %d is not in the opcode table", name, mode)
		}
	}
}

// TestOpcodesAreUnambiguous checks that no 16-bit word matches more than one
// opcode. Step executes the first match, thus the table order must not matter.
func TestOpcodesAreUnambiguous(t *testing.T) {
	t.Parallel()

	for word := range 0x10000 {
		matches := 0
		for _, opcode := range Opcodes[word>>12] {
			if uint16(word)&opcode.Info.Mask == opcode.Info.Value {
				matches++
			}
		}
		assert.True(t, matches <= 1, "word %04X matches %d opcodes", word, matches)
	}
}

func TestInstructionIdentityRegistryIsComplete(t *testing.T) {
	t.Parallel()

	assert.Len(t, Instructions, int(OpcodeIDMax))
	for name, ins := range Instructions {
		assert.Equal(t, name, ins.Name)

		id, ok := NameToOpcodeID[name]
		assert.True(t, ok, "instruction %s", name)
		assert.NotEqual(t, InvalidOpcodeID, id, "instruction %s", name)
		assert.Equal(t, name, OpcodeIDToName[id])
	}
}
