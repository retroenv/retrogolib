// Package cpu6502 provides SingleStepTests/65x02 JSON-based single-step tests.
//
// To download test data and run:
//
//	make -C testdata cpu6502
//	make test-integration
package cpu6502

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

const (
	// ssMaxFailures limits the number of failures reported per file.
	ssMaxFailures = 10
)

// TestSingleStep discovers and runs all SingleStepTests/65x02 JSON test files.
func TestSingleStep(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping long-running single-step integration test in short mode")
	}

	dataDir := getSingleStepDir(t)

	entries, err := os.ReadDir(dataDir)
	assert.NoError(t, err)

	found := false
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		subDir := filepath.Join(dataDir, entry.Name())
		runSingleStepSubdir(t, subDir, entry.Name())
		found = true
	}

	if !found {
		t.Skipf("no test subdirectories found in %s", dataDir)
	}
}

// ss6502State represents the CPU state in the SingleStepTests JSON format.
type ss6502State struct {
	PC  uint16      `json:"pc"`
	S   uint8       `json:"s"`
	A   uint8       `json:"a"`
	X   uint8       `json:"x"`
	Y   uint8       `json:"y"`
	P   uint8       `json:"p"`
	RAM [][2]uint32 `json:"ram"`
}

// ss6502TestCase represents a single test case from the JSON files.
type ss6502TestCase struct {
	Name    string      `json:"name"`
	Initial ss6502State `json:"initial"`
	Final   ss6502State `json:"final"`
	Cycles  [][]any     `json:"cycles"`
}

// getSingleStepDir returns the path to the 6502 SingleStepTests data directory,
// skipping the test if it is not found.
// ssSparseMemory implements BasicMemory using a sparse map for test isolation.
type ssSparseMemory struct {
	data map[uint16]uint8
}

// Read returns the byte at the given address, or 0 if not set.
func (m *ssSparseMemory) Read(address uint16) uint8 {
	return m.data[address]
}

// Write stores a byte at the given address.
func (m *ssSparseMemory) Write(address uint16, value uint8) {
	m.data[address] = value
}

func getSingleStepDir(t *testing.T) string {
	t.Helper()

	if dir := os.Getenv("CPU6502_TESTDATA"); dir != "" {
		return dir
	}

	_, thisFile, _, ok := runtime.Caller(0)
	assert.True(t, ok)

	dir := filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "testdata", "cpu6502", "65x02")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Skipf("SingleStepTests 6502 data not found at %s (run 'make -C testdata cpu6502' to download)", dir)
	}

	return dir
}

// runSingleStepSubdir runs all JSON test files in a subdirectory.
func runSingleStepSubdir(t *testing.T, dir, variant string) {
	t.Helper()

	versionDir := filepath.Join(dir, "v1")
	if _, err := os.Stat(versionDir); err == nil {
		dir = versionDir
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Logf("Skipping %s: cannot read directory: %v", variant, err)
		return
	}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}

		filePath := filepath.Join(dir, entry.Name())
		opName := entry.Name()[:len(entry.Name())-len(".json")]

		cpuVariant := ssVariantForDir(variant)
		t.Run(fmt.Sprintf("%s/%s", variant, opName), func(t *testing.T) {
			runSingleStepFile(t, filePath, cpuVariant)
		})
	}
}

// ssVariantForDir maps a test data directory name to a CPU variant.
func ssVariantForDir(dir string) CPUVariant {
	switch dir {
	case "nes6502":
		return VariantNES6502
	case "synertek65c02":
		return VariantSynertek65C02
	case "rockwell65c02", "wdc65c02":
		return Variant65C02
	default:
		return VariantNMOS6502
	}
}

// runSingleStepFile executes all test cases from a single JSON file. The NMOS
// variants run with and without a cycle hook, because each mode has its own
// execution path.
func runSingleStepFile(t *testing.T, path string, variant CPUVariant) {
	t.Helper()

	data, err := os.ReadFile(path)
	assert.NoError(t, err)
	if len(data) == 0 {
		t.Skipf("empty test file %s", path)
	}

	var testCases []ss6502TestCase
	err = json.Unmarshal(data, &testCases)
	assert.NoError(t, err)

	runSingleStepCases(t, testCases, variant, false)
	if variant < Variant65C02 {
		t.Run("cycle-hook", func(t *testing.T) {
			runSingleStepCases(t, testCases, variant, true)
		})
	}
}

// runSingleStepCases executes the test cases and stops after ssMaxFailures failures.
func runSingleStepCases(t *testing.T, testCases []ss6502TestCase, variant CPUVariant, cycleHook bool) {
	t.Helper()

	failures := 0
	for _, tc := range testCases {
		if !runSingleStepCase(t, tc, variant, cycleHook) {
			failures++
			if failures >= ssMaxFailures {
				t.Logf("Stopping after %d failures", failures)
				return
			}
		}
	}
}

// runSingleStepCase executes a single test case and returns true if it passed.
// With cycleHook, it also compares each bus cycle.
func runSingleStepCase(t *testing.T, tc ss6502TestCase, variant CPUVariant, cycleHook bool) bool {
	t.Helper()

	mem := &ssSparseMemory{data: make(map[uint16]uint8, len(tc.Initial.RAM)+2)}
	for _, entry := range tc.Initial.RAM {
		mem.data[uint16(entry[0])] = uint8(entry[1])
	}
	// Ensure reset vector is set so New() can read the initial PC.
	// Only write each byte if the test case didn't specify it, to preserve the test state.
	if _, ok := mem.data[ResetAddress]; !ok {
		mem.data[ResetAddress] = uint8(tc.Initial.PC)
	}
	if _, ok := mem.data[ResetAddress+1]; !ok {
		mem.data[ResetAddress+1] = uint8(tc.Initial.PC >> 8)
	}

	memory, err := NewMemory(mem)
	assert.NoError(t, err)

	cycles := &ssCycleRecorder{memory: mem}
	options := []Option{WithVariant(variant)}
	if cycleHook {
		options = append(options, WithCycleHook(cycles.clock))
	}
	cpu := newTestCPU(t, memory, options...)

	// Load initial CPU state.
	cpu.PC = tc.Initial.PC
	cpu.SP = tc.Initial.S
	cpu.A = tc.Initial.A
	cpu.X = tc.Initial.X
	cpu.Y = tc.Initial.Y
	cpu.setFlags(tc.Initial.P)

	stepErr := cpu.Step()
	assert.NoError(t, stepErr)
	// KIL has no next instruction. The fixture records a finite halt interval.
	for cpu.jammed && len(cycles.accesses) < len(tc.Cycles) {
		assert.NoError(t, cpu.Step())
	}
	if cycleHook {
		assert.Equal(t, tc.Cycles, cycles.accesses, tc.Name)
	}
	if ssCyclesComparable(mem.data[tc.Initial.PC], variant, cycleHook) {
		assert.Equal(t, uint64(initialCycles+len(tc.Cycles)), cpu.Cycles(), tc.Name)
	}

	return verifySingleStepCase(t, tc, cpu, mem)
}

// ssCyclesComparable reports if the corpus cycle count applies to the opcode.
// For 65C02 opcode 0x5c the table uses the 8 cycles of the W65C02S datasheet.
// Variant65C02 shares one table for WDC and Rockwell, so the 2 cycles that the
// Rockwell corpus records for opcode 0xcb do not apply to it.
// The corpus records a finite halt interval for KIL. Without a cycle hook, the
// CPU does not halt, so that interval does not apply.
func ssCyclesComparable(opcode uint8, variant CPUVariant, cycleHook bool) bool {
	switch {
	case variant < Variant65C02:
		return cycleHook || Opcodes[opcode].Instruction != KilInst
	case opcode == 0x5c:
		return false
	default:
		return variant != Variant65C02 || opcode != 0xcb
	}
}

// ssCycleRecorder records the address, data, and direction of each bus cycle.
type ssCycleRecorder struct {
	accesses [][]any
	memory   *ssSparseMemory
}

func (r *ssCycleRecorder) clock(cycle BusCycle) bool {
	direction := "read"
	value := cycle.Value
	if cycle.Write {
		direction = "write"
	} else {
		value = r.memory.Read(cycle.Address)
	}
	r.accesses = append(r.accesses, []any{float64(cycle.Address), float64(value), direction})
	return false
}

// verifySingleStepCase compares the CPU state against the expected final state.
func verifySingleStepCase(t *testing.T, tc ss6502TestCase, cpu *CPU, mem *ssSparseMemory) bool {
	t.Helper()

	passed := true

	if cpu.PC != tc.Final.PC {
		assert.Equal(t, tc.Final.PC, cpu.PC)
		passed = false
	}

	if cpu.SP != tc.Final.S {
		assert.Equal(t, tc.Final.S, cpu.SP)
		passed = false
	}

	if cpu.A != tc.Final.A {
		assert.Equal(t, tc.Final.A, cpu.A)
		passed = false
	}

	if cpu.X != tc.Final.X {
		assert.Equal(t, tc.Final.X, cpu.X)
		passed = false
	}

	if cpu.Y != tc.Final.Y {
		assert.Equal(t, tc.Final.Y, cpu.Y)
		passed = false
	}

	// Compare P flags: mask out bit 5 (unused, always 1) and bit 4 (B flag, varies).
	const pMask = uint8(0b1100_1111)
	gotP := cpu.GetFlags() & pMask
	wantP := tc.Final.P & pMask
	if gotP != wantP {
		assert.Equal(t, wantP, gotP)
		passed = false
	}

	for _, entry := range tc.Final.RAM {
		addr := uint16(entry[0])
		want := uint8(entry[1])
		got := mem.Read(addr)
		if got != want {
			assert.Equal(t, want, got)
			passed = false
		}
	}

	return passed
}

// This assertion verifies that ssSparseMemory implements BasicMemory at compile time.
var _ BasicMemory = (*ssSparseMemory)(nil)
