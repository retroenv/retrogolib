// Package cpu6502 provides a complete MOS Technology 6502 CPU emulation.
//
// The 6502 is an 8-bit microprocessor that was widely used in home computers,
// video game consoles, and other systems in the 1970s and 1980s. This package
// implements instruction-level emulation including:
//
//   - Full instruction set with all addressing modes
//   - Accurate flag handling (N, V, Z, C, I, D, B)
//   - Stack operations and interrupt handling
//   - Memory access through a configurable backend
//   - Debugging and tracing capabilities
//
// # Basic Usage
//
//	memory, err := cpu6502.NewMemory(bus)
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	// Set the reset vector before constructing the CPU.
//	memory.WriteWord(cpu6502.ResetAddress, 0x8000)
//
//	cpu, err := cpu6502.New(memory)
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	// Load program
//	memory.Write(0x8000, 0xA9) // LDA #$42
//	memory.Write(0x8001, 0x42)
//
//	// Execute instructions
//	for {
//		if err := cpu.Step(); err != nil {
//			log.Fatal(err)
//		}
//	}
//
// # Memory Layout
//
//   - 0x0000-0x00FF: Zero page (fast access)
//   - 0x0100-0x01FF: Stack
//   - 0x0200-0xFFF9: Backend-defined memory and I/O
//   - 0xFFFA-0xFFFB: NMI vector
//   - 0xFFFC-0xFFFD: Reset vector
//   - 0xFFFE-0xFFFF: IRQ/BRK vector
//
// # Registers
//
//   - A: Accumulator (8-bit)
//   - X, Y: Index registers (8-bit)
//   - PC: Program counter (16-bit)
//   - SP: Stack pointer (8-bit, points into 0x0100-0x01FF)
//   - P: Processor status flags (8-bit)
//
// # Addressing Modes
//
// The 6502 supports various addressing modes:
//   - Immediate: #$42
//   - Zero page: $42
//   - Zero page,X: $42,X
//   - Absolute: $1234
//   - Absolute,X: $1234,X
//   - Absolute,Y: $1234,Y
//   - Indirect: ($1234)
//   - Indexed indirect: ($42,X)
//   - Indirect indexed: ($42),Y
//
// # Thread Safety
//
// Drive instruction execution from one goroutine. TriggerIrq, TriggerNMI,
// SetIRQ, and StallCycles may be called concurrently to request asynchronous
// events.
//
// # Accuracy
//
// This implementation includes cycle-accurate timing and historically accurate
// behavior, including the famous JMP ($xxFF) page boundary bug for maximum
// compatibility with original 6502 software.
//
// # Interrupt and Stall Behavior
//
// SetIRQ models the level-sensitive IRQ input. The caller keeps the input active
// until the interrupt source clears it. TriggerIrq queues one request for callers
// that do not model the input level. TriggerNMI records one edge because NMI is
// edge-sensitive. CheckInterrupts gives NMI priority and services IRQ only when
// the interrupt-disable flag is clear.
//
// The CPU reads the NMI and IRQ/BRK vectors during each interrupt sequence.
// This permits mapped memory and interrupt-priority hardware to supply the vector
// that is active at that time. Hardware interrupts push a status byte with the B
// bit clear. BRK pushes the B bit set.
//
// StallCycles models an external hold, such as RDY or DMA. Each stalled Step
// advances the cycle count by one without fetching or executing an instruction.
// Interrupt sampling waits until the stall ends.
//
// KIL on the NMOS variants and STP on the WDC 65C02 stop the CPU until Reset.
// Each Step then advances the cycle count by one, and CheckInterrupts services
// no interrupt. WAI on the WDC 65C02 stops the CPU until the IRQ or NMI input
// is active. CheckInterrupts then services the interrupt. A masked IRQ ends the
// wait without an interrupt sequence, and the next Step executes the
// instruction after WAI. The Rockwell and Synertek variants execute the WAI and
// STP opcodes as NOPs.
//
// These rules follow sections 3.4, 3.6, 3.10, and 3.15 and Table 3-1 of the
// [W65C02S Datasheet].
//
// # Stack Events
//
// WithStackEventHook observes each byte pushed or pulled by instructions and
// IRQ/NMI entry, without adding memory accesses. For an initialized memory:
//
//	var events []cpu6502.StackEvent
//	cpu, err := cpu6502.New(memory, cpu6502.WithStackEventHook(func(event cpu6502.StackEvent) {
//		events = append(events, event)
//	}))
//	if err != nil {
//		log.Fatal(err)
//	}
//
// Events run synchronously after SP changes, after a push writes memory and
// before a pull reads it. Hooks must not reenter execution or mutate CPU state
// or memory. TXS, Reset, and direct SP assignments do not emit events.
//
// PC identifies the instruction or interrupted address. IRQ/NMI events have a
// zero Opcode; use Interrupt to distinguish them from BRK. Cycle is the count
// at the start of the instruction or interrupt, shared by all of its events,
// rather than the timing of each bus access. Wrapped identifies an SP wrap
// within page one; it does not by itself diagnose overflow or underflow.
//
// [W65C02S Datasheet]: https://www.westerndesigncenter.com/wdc/documentation/w65c02s.pdf
package cpu6502
