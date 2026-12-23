package cpu6502

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestNextPC(t *testing.T) {
	for _, tc := range []struct {
		data   []byte
		target uint16
	}{
		{[]byte{0x20, 0x34, 0x12}, 0x1234},
		{[]byte{0x4c, 0x78, 0x56}, 0x5678},
		{[]byte{0xd0, 0xfd}, 0xffff},
		{[]byte{0xf0, 0xfd}, 2},
		{[]byte{0xea}, 1},
	} {
		ins, ok := Decode(0, tc.data)
		assert.True(t, ok)
		pc, ok := ins.NextPC(Registers{}, nil)
		assert.True(t, ok)
		assert.Equal(t, tc.target, pc)
	}
}

func TestWrappedControlFlowReads(t *testing.T) {
	for _, tc := range []struct {
		code              []byte
		sp                byte
		low, high, target uint16
	}{
		{[]byte{0x6c, 0xff, 0x12}, 0, 0x12ff, 0x1200, 0xffff},
		{[]byte{0x60}, 0xfe, 0x01ff, 0x0100, 0},
		{[]byte{0x40}, 0xfd, 0x01ff, 0x0100, 0xffff},
	} {
		ins, ok := Decode(0, tc.code)
		assert.True(t, ok)
		regs := Registers{SP: tc.sp}
		_, ok = ins.NextPC(regs, nil)
		assert.False(t, ok)
		pc, ok := ins.NextPC(regs, func(low, high uint16) (uint16, bool) {
			assert.Equal(t, tc.low, low)
			assert.Equal(t, tc.high, high)
			return 0xffff, true
		})
		assert.True(t, ok)
		assert.Equal(t, tc.target, pc)
	}
}

func TestEffectiveAddress(t *testing.T) {
	regs := Registers{
		X: 2,
		Y: 3,
	}
	for _, tc := range []struct {
		data []byte
		want uint16
	}{
		{[]byte{0xb5, 0xff}, 1},
		{[]byte{0xb6, 0xff}, 2},
		{[]byte{0xbd, 0xff, 0xff}, 1},
		{[]byte{0xb9, 0xff, 0xff}, 2},
		{[]byte{0xa1, 0xfd}, 0xfffe},
		{[]byte{0xb1, 0xff}, 1},
	} {
		ins, ok := Decode(0, tc.data)
		assert.True(t, ok)
		addr, ok := ins.EffectiveAddress(regs, func(low, high uint16) (uint16, bool) {
			assert.Equal(t, uint16(255), low)
			assert.Equal(t, uint16(0), high)
			return 0xfffe, true
		})
		assert.True(t, ok)
		assert.Equal(t, tc.want, addr)
	}
}

func TestStackBounds(t *testing.T) {
	for _, tc := range []struct {
		opcode, sp byte
		want       int
	}{
		{0x20, 1, -1}, {0x48, 0, -1}, {0x60, 0xff, 257}, {0x40, 0xfe, 257}, {0x9a, 0xff, 0x30},
	} {
		ins, ok := Decode(0, []byte{tc.opcode, 0, 0})
		assert.True(t, ok)
		assert.Equal(t, tc.want, ins.StackPointerAfter(Registers{
			X:  0x30,
			SP: tc.sp,
		}))
	}
}
