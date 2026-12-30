package cpu6502

// CPUVariant represents a CPU variant within the 6502 family.
type CPUVariant int

const (
	VariantNMOS6502      CPUVariant = iota // Original NMOS 6502
	VariantNES6502                         // NES 2A03/2A07: NMOS 6502 with decimal mode disabled
	Variant6507                            // MOS 6507: 6502 with 13-bit address bus, no IRQ/NMI pins (Atari 2600)
	Variant6510                            // MOS 6510: 6502 with built-in 6-bit I/O port at $0000-$0001 (Commodore 64)
	Variant65C02                           // WDC W65C02S: Rockwell extensions (RMB/SMB/BBR/BBS) plus WAI and STP
	VariantSynertek65C02                   // Synertek 65C02: 65C02 without Rockwell bit-manipulation extensions
	VariantRockwell65C02                   // Rockwell R65C02: Rockwell extensions, WAI and STP opcodes are NOPs
)

// PreExecutionHook is called after instruction decoding and before execution.
type PreExecutionHook func(cpu *CPU, ins *Instruction, params ...any)

type options struct {
	cycleHook        CycleHook
	preExecutionHook PreExecutionHook
	stackEventHook   StackEventHook // receives stack pushes and pulls during execution

	tracing bool
	variant CPUVariant
}

// Option configures a CPU constructor option.
type Option func(*options)

// PreExecutionHook returns the current hook. A nil value means disabled.
func (c *CPU) PreExecutionHook() PreExecutionHook {
	if hook := c.preHook.Load(); hook != nil {
		return *hook
	}
	return nil
}

// SetPreExecutionHook replaces the hook. A nil hook disables it.
// A callback already in progress can finish after this method returns.
func (c *CPU) SetPreExecutionHook(hook PreExecutionHook) {
	var next *PreExecutionHook
	if hook != nil {
		next = &hook
	}

	c.preHook.Store(next)
}

// SetStackEventHook replaces the stack hook. A nil hook disables it.
// A callback already in progress can finish after this method returns.
func (c *CPU) SetStackEventHook(hook StackEventHook) {
	var next *StackEventHook
	if hook != nil {
		next = &hook
	}

	c.stackHook.Store(next)
}

// StackEventHook returns the current hook. A nil value means disabled.
func (c *CPU) StackEventHook() StackEventHook {
	if hook := c.stackHook.Load(); hook != nil {
		return *hook
	}
	return nil
}

// WithCycleHook enables bus-cycle execution for NMOS CPU variants. The hook
// clocks external devices before each bus access. See CycleHook for DMA use.
func WithCycleHook(hook CycleHook) Option {
	return func(options *options) {
		options.cycleHook = hook
	}
}

// WithStackEventHook sets a hook that receives each CPU stack push and pull.
// A nil hook disables events. See StackEventHook for callback timing and usage.
func WithStackEventHook(hook StackEventHook) Option {
	return func(options *options) {
		options.stackEventHook = hook
	}
}

// WithTracing enables tracing for the program.
func WithTracing() Option {
	return func(options *options) {
		options.tracing = true
	}
}

// WithPreExecutionHook sets a hook that is called before each instruction is executed.
// It can be used to read a memory value before the instruction overwrites it.
func WithPreExecutionHook(hook PreExecutionHook) Option {
	return func(options *options) {
		options.preExecutionHook = hook
	}
}

// WithVariant sets the CPU variant.
func WithVariant(v CPUVariant) Option {
	return func(options *options) {
		options.variant = v
	}
}

func newOptions(optionList ...Option) options {
	opts := options{}
	for _, option := range optionList {
		if option != nil {
			option(&opts)
		}
	}

	return opts
}
