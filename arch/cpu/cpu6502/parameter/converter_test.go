package parameter

import (
	"testing"

	"github.com/retroenv/retrogolib/arch/cpu/cpu6502"
	"github.com/retroenv/retrogolib/assert"
)

func TestParameterAbsolute(t *testing.T) {
	cfg := Config{
		AbsolutePrefix: "a:",
	}
	conv := New(cfg)
	var s string
	var err error

	s, err = conv.Absolute(cpu6502.Absolute(0x1000))
	assert.NoError(t, err)
	assert.Equal(t, "a:$1000", s)

	s, err = conv.AbsoluteX(cpu6502.Absolute(0x1000))
	assert.NoError(t, err)
	assert.Equal(t, "a:$1000,X", s)

	s, err = conv.AbsoluteY(cpu6502.Absolute(0x1000))
	assert.NoError(t, err)
	assert.Equal(t, "a:$1000,Y", s)
}

func TestParameterZeroPage(t *testing.T) {
	cfg := Config{
		ZeroPagePrefix: "<",
	}
	conv := New(cfg)
	var s string
	var err error

	s, err = conv.ZeroPage(cpu6502.ZeroPage(0x10))
	assert.NoError(t, err)
	assert.Equal(t, "<$10", s)

	s, err = conv.ZeroPageX(cpu6502.ZeroPage(0x10))
	assert.NoError(t, err)
	assert.Equal(t, "<$10,X", s)

	s, err = conv.ZeroPageY(cpu6502.ZeroPage(0x10))
	assert.NoError(t, err)
	assert.Equal(t, "<$10,Y", s)
}

func TestParameterIndirect(t *testing.T) {
	cfg := Config{
		IndirectPrefix: "[",
		IndirectSuffix: "]",
	}
	conv := New(cfg)
	var s string
	var err error

	s, err = conv.Indirect(cpu6502.Indirect(0x1000))
	assert.NoError(t, err)
	assert.Equal(t, "[$1000]", s)

	s, err = conv.IndirectX(cpu6502.Indirect(0x1000))
	assert.NoError(t, err)
	assert.Equal(t, "[$1000,X]", s)

	s, err = conv.IndirectY(cpu6502.Indirect(0x1000))
	assert.NoError(t, err)
	assert.Equal(t, "[$1000],Y", s)
}

func TestParameterImmediate(t *testing.T) {
	t.Parallel()
	conv := New(Config{})

	s := conv.Immediate(0x42)
	assert.Equal(t, "#$42", s)

	s = conv.Immediate(0xFF)
	assert.Equal(t, "#$FF", s)

	s = conv.Immediate(0x00)
	assert.Equal(t, "#$00", s)
}

func TestParameterAccumulator(t *testing.T) {
	t.Parallel()
	conv := New(Config{})

	s := conv.Accumulator()
	assert.Equal(t, "a", s)
}

func TestParameterRelative(t *testing.T) {
	t.Parallel()
	conv := New(Config{})

	s := conv.Relative(0x1000)
	assert.Equal(t, "$1000", s)

	s = conv.Relative(nil)
	assert.Equal(t, "", s)
}

func TestParameterStringValues(t *testing.T) {
	t.Parallel()
	cfg := Config{
		AbsolutePrefix: "abs:",
		ZeroPagePrefix: "zp:",
		IndirectPrefix: "(",
		IndirectSuffix: ")",
	}
	conv := New(cfg)

	// Test string parameters
	s, err := conv.Absolute("LABEL")
	assert.NoError(t, err)
	assert.Equal(t, "abs:LABEL", s)

	s, err = conv.ZeroPage("ZP_LABEL")
	assert.NoError(t, err)
	assert.Equal(t, "zp:ZP_LABEL", s)

	s, err = conv.Indirect("IND_LABEL")
	assert.NoError(t, err)
	assert.Equal(t, "(IND_LABEL)", s)
}

func TestParameterErrorCases(t *testing.T) {
	t.Parallel()
	conv := New(Config{})

	// Test unsupported types
	_, err := conv.Absolute([]int{1, 2, 3})
	assert.ErrorContains(t, err, "unsupported param type")

	_, err = conv.ZeroPage(map[string]int{"key": 1})
	assert.ErrorContains(t, err, "unsupported param type")

	_, err = conv.Indirect(42.5)
	assert.ErrorContains(t, err, "unsupported param type")
}

func TestConverterConfiguration(t *testing.T) {
	t.Parallel()

	// Test different configurations
	cfg1 := Config{
		AbsolutePrefix: "ABS:",
		ZeroPagePrefix: "ZP:",
		IndirectPrefix: "<",
		IndirectSuffix: ">",
	}
	conv1 := New(cfg1)

	s, err := conv1.Absolute(0x2000)
	assert.NoError(t, err)
	assert.Equal(t, "ABS:$2000", s)

	s, err = conv1.ZeroPage(0x80)
	assert.NoError(t, err)
	assert.Equal(t, "ZP:$80", s)

	s, err = conv1.Indirect(cpu6502.Indirect(0x3000))
	assert.NoError(t, err)
	assert.Equal(t, "<$3000>", s)

	// Test empty configuration
	cfg2 := Config{}
	conv2 := New(cfg2)

	s, err = conv2.Absolute(0x4000)
	assert.NoError(t, err)
	assert.Equal(t, "$4000", s)
}

func TestParameterIntTypes(t *testing.T) {
	t.Parallel()
	conv := New(Config{})

	// Test different addressing mode types
	s, err := conv.AbsoluteX(cpu6502.AbsoluteX(0x5000))
	assert.NoError(t, err)
	assert.Equal(t, "$5000,X", s)

	s, err = conv.AbsoluteY(cpu6502.AbsoluteY(0x6000))
	assert.NoError(t, err)
	assert.Equal(t, "$6000,Y", s)

	s, err = conv.ZeroPageX(cpu6502.ZeroPageX(0x70))
	assert.NoError(t, err)
	assert.Equal(t, "$70,X", s)

	s, err = conv.ZeroPageY(cpu6502.ZeroPageY(0x80))
	assert.NoError(t, err)
	assert.Equal(t, "$80,Y", s)

	s, err = conv.IndirectX(cpu6502.IndirectX(0x7000))
	assert.NoError(t, err)
	assert.Equal(t, "$7000,X", s)

	s, err = conv.IndirectY(cpu6502.IndirectY(0x8000))
	assert.NoError(t, err)
	assert.Equal(t, "$8000,Y", s)
}

func TestAssembly(t *testing.T) {
	cfg := Config{
		IndirectPrefix: "(",
		IndirectSuffix: ")",
	}
	original := New(cfg)
	cfg.UppercaseAccumulator = true
	cfg.ShortIndirect = true
	debug := New(cfg)
	for _, tc := range []struct {
		opcode          byte
		original, debug string
	}{
		{0x0a, "ASL a", "ASL A"},
		{0xa1, "LDA ($0040,X)", "LDA ($40,X)"},
		{0xb1, "LDA ($0040),Y", "LDA ($40),Y"},
		{0x6c, "JMP ($0040)", "JMP ($0040)"},
		{0xd0, "BNE $8042", "BNE $8042"},
		{0xea, "NOP", "NOP"},
	} {
		ins, ok := cpu6502.Decode(0x8000, []byte{tc.opcode, 0x40, 0})
		assert.True(t, ok)
		assert.Equal(t, tc.original, original.Assembly(ins))
		assert.Equal(t, tc.debug, debug.Assembly(ins))
	}
}

func TestExpression(t *testing.T) {
	conv := New(Config{
		AbsolutePrefix: "a:",
		IndirectPrefix: "(",
		IndirectSuffix: ")",
		ZeroPagePrefix: "z:",
	})
	for _, tc := range []struct {
		mode cpu6502.AddressingMode
		want string
	}{
		{cpu6502.ImmediateAddressing, "#LABEL"},
		{cpu6502.RelativeAddressing, "LABEL"},
		{cpu6502.AbsoluteAddressing, "a:LABEL"},
		{cpu6502.AbsoluteXAddressing, "a:LABEL,X"},
		{cpu6502.AbsoluteYAddressing, "a:LABEL,Y"},
		{cpu6502.ZeroPageAddressing, "z:LABEL"},
		{cpu6502.ZeroPageXAddressing, "z:LABEL,X"},
		{cpu6502.ZeroPageYAddressing, "z:LABEL,Y"},
		{cpu6502.IndirectAddressing, "(LABEL)"},
		{cpu6502.IndirectXAddressing, "(LABEL,X)"},
		{cpu6502.IndirectYAddressing, "(LABEL),Y"},
	} {
		got, err := conv.Expression(tc.mode, "LABEL")
		assert.NoError(t, err)
		assert.Equal(t, tc.want, got)
	}
}

// TestExpressionWithoutOperand checks modes without an operand. Expression
// previously discarded the text for these modes and did not return an error.
func TestExpressionWithoutOperand(t *testing.T) {
	conv := New(Config{})
	for _, mode := range []cpu6502.AddressingMode{cpu6502.ImpliedAddressing, cpu6502.AccumulatorAddressing} {
		_, err := conv.Expression(mode, "LABEL")
		assert.ErrorContains(t, err, "LABEL")
	}

	got, err := conv.Expression(cpu6502.AccumulatorAddressing, "")
	assert.NoError(t, err)
	assert.Equal(t, "a", got)
}
