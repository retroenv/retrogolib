package cpu6502

import (
	"sync"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestNewRejectsNilMemory(t *testing.T) {
	t.Parallel()

	cpu, err := New(nil)
	assert.ErrorIs(t, err, ErrNilMemory)
	assert.Nil(t, cpu)
}

func TestStateIncludesUnusedFlag(t *testing.T) {
	t.Parallel()

	cpu := cpuTestSetup(t)
	cpu.Flags.U = 1

	assert.Equal(t, cpu.Flags, cpu.State().Flags)
}

func TestResetClearsTransientExecutionState(t *testing.T) {
	t.Parallel()

	cpu := cpuTestSetup(t)
	cpu.branchTaken = true
	cpu.TraceStep = TraceStep{
		PC:             0x1234,
		OpcodeOperands: []byte{0xea},
	}

	cpu.Reset()

	assert.False(t, cpu.branchTaken)
	assert.Equal(t, TraceStep{}, cpu.TraceStep)
}

// TestConcurrentInterruptRequestsAndStalls verifies the documented contract
// that interrupt requests and stalls can come from another goroutine. Run it
// with the race detector to check the synchronization.
func TestConcurrentInterruptRequestsAndStalls(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts []Option
	}{
		{name: "instruction mode"},
		{name: "bus-cycle mode", opts: []Option{WithCycleHook(func(BusCycle) bool {
			return false
		})}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			memory, err := NewMemory(&testMemory{})
			assert.NoError(t, err)
			memory.WriteWord(ResetAddress, 0x8000)
			memory.WriteWord(NMIAddress, 0x8000)
			memory.WriteWord(IrqAddress, 0x8000)
			for address := uint16(0x8000); address < 0x8100; address++ {
				memory.Write(address, 0xea)
			}
			cpu := newTestCPU(t, memory, append(tt.opts, WithVariant(VariantNMOS6502))...)

			// The consumer runs more Steps than the producer queues stall cycles,
			// so at least one Step executes an instruction. The ratio makes the
			// cycle assertion independent of the goroutine schedule.
			const (
				requestIterations = 2000
				stepIterations    = 2 * requestIterations
			)
			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range requestIterations {
					cpu.TriggerNMI()
					cpu.TriggerIrq()
					cpu.SetIRQ(true)
					cpu.SetIRQ(false)
					cpu.StallCycles(1)
				}
			}()
			for range stepIterations {
				cpu.CheckInterrupts()
				assert.NoError(t, cpu.Step())
			}
			wg.Wait()

			// A Step consumes one pending stall cycle or executes an instruction.
			// The cheapest instruction costs two cycles, so the total is greater
			// than one cycle per Step.
			assert.True(t, cpu.Cycles() > initialCycles+stepIterations)
		})
	}
}

func TestBranchValidatesTarget(t *testing.T) {
	t.Parallel()

	cpu := cpuTestSetup(t)

	assert.ErrorIs(t, bcc(cpu), ErrMissingParameter)
	assert.ErrorIs(t, bcc(cpu, "invalid"), ErrInvalidParameterType)
}

func newTestCPU(t *testing.T, memory *Memory, options ...Option) *CPU {
	t.Helper()

	cpu, err := New(memory, options...)
	assert.NoError(t, err)
	return cpu
}

func TestNewRejectsEmptyMemory(t *testing.T) {
	_, err := New(&Memory{})
	assert.ErrorIs(t, err, ErrNilMemory)
}

// TestImmediateNOPDoesNotReadOperandAddress verifies that an immediate NOP does
// not use its operand as a memory address.
func TestImmediateNOPDoesNotReadOperandAddress(t *testing.T) {
	for _, opcode := range []byte{0x80, 0x82, 0x89, 0xc2, 0xe2} {
		mem := &readRecorder{
			data: map[uint16]uint8{
				0x0000: opcode,
				0x0001: 0x42,
			},
		}
		memory, err := NewMemory(mem)
		assert.NoError(t, err)
		cpu := newTestCPU(t, memory)
		mem.reads = nil

		assert.NoError(t, cpu.Step())
		assert.Equal(t, []uint16{0x0000, 0x0001}, mem.reads, "opcode 0x%02x", opcode)
	}
}

type readRecorder struct {
	data  map[uint16]uint8
	reads []uint16
}

func (m *readRecorder) Read(address uint16) uint8 {
	m.reads = append(m.reads, address)
	return m.data[address]
}

func (m *readRecorder) Write(address uint16, value uint8) {
	m.data[address] = value
}
