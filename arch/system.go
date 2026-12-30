package arch

import (
	"strings"

	"github.com/retroenv/retrogolib/set"
)

// System represents a complete retro computing system.
// This is separate from CPU architecture and handles system-specific
// concerns like executable format, system calls, and runtime constraints.
type System string

// Supported systems.
const (
	// AppleIIGS represents the Apple IIGS home computer.
	// Uses the WDC 65C816 processor.
	AppleIIGS System = "apple-iigs"

	// Atari2600 represents the Atari 2600 (VCS) home video game console.
	// Uses the MOS 6507 processor (6502 with 13-bit address bus, no IRQ/NMI).
	Atari2600 System = "atari-2600"

	// CHIP8System represents the Chip-8 virtual machine system.
	// Used on COSMAC VIP, Telmac 1800, ETI 660, and modern emulators.
	CHIP8System System = "chip8"

	// CoCo represents the Tandy TRS-80 Color Computer series.
	// Uses the Motorola 6809E processor.
	CoCo System = "coco"

	// CPM represents the CP/M operating system.
	CPM System = "cpm"

	// DOS represents MS-DOS and compatible systems.
	DOS System = "dos"

	// GameBoy represents the original Nintendo Game Boy and Game Boy Pocket handheld systems.
	// Use GameBoyColor for software that requires Game Boy Color hardware.
	GameBoy System = "gameboy"

	// GameBoyColor represents the Nintendo Game Boy Color system.
	// The short identifier "gbc" is the established profile name in dependent tools.
	GameBoyColor System = "gbc"

	// Generic represents a generic system without specific hardware quirks.
	// Can be used for any CPU architecture when no system-specific behavior is needed.
	Generic System = "generic"

	// Genesis represents the Sega Genesis and Mega Drive systems.
	// Uses the Motorola 68000 processor with a Z80 sound coprocessor.
	Genesis System = "genesis"

	// Intellivision represents the Mattel Intellivision game console.
	// It uses the General Instrument CP1610 processor.
	Intellivision System = "intellivision"

	// MasterSystem represents the Sega Master System.
	// Uses the Zilog Z80 processor.
	MasterSystem System = "sms"

	// NES represents the Nintendo Entertainment System (Famicom).
	NES System = "nes"

	// SNES represents the Super Nintendo Entertainment System (Super Famicom).
	// Uses the WDC 65C816 processor.
	SNES System = "snes"

	// Vectrex represents the GCE/Milton Bradley Vectrex home video game console.
	// Uses the Motorola 6809 processor with a vector display.
	Vectrex System = "vectrex"

	// ZXSpectrum represents the Sinclair ZX Spectrum home computer series.
	ZXSpectrum System = "zx-spectrum"
)

// allSupportedSystems defines the single source of truth for supported systems.
// Adding a new system requires updating only this slice.
var allSupportedSystems = []System{
	AppleIIGS,
	Atari2600,
	CHIP8System,
	CoCo,
	CPM,
	DOS,
	GameBoy,
	GameBoyColor,
	Generic,
	Genesis,
	Intellivision,
	MasterSystem,
	NES,
	SNES,
	Vectrex,
	ZXSpectrum,
}

// supportedSystemsSet provides O(1) lookup performance for system validation.
var supportedSystemsSet = set.NewFromSlice(allSupportedSystems)

// String returns the string representation of the system.
func (s System) String() string {
	return string(s)
}

// IsValid returns true if the system is supported.
func (s System) IsValid() bool {
	return supportedSystemsSet.Contains(s)
}

// SystemFromString creates a System from a string.
// Returns the system and true if valid, or empty System and false if invalid.
// The comparison is case-insensitive.
func SystemFromString(s string) (System, bool) {
	sys := System(strings.ToLower(s))
	if sys.IsValid() {
		return sys, true
	}
	return "", false
}

// SupportedSystems returns a slice of all supported systems.
func SupportedSystems() []System {
	// Return a copy to prevent external mutation
	result := make([]System, len(allSupportedSystems))
	copy(result, allSupportedSystems)
	return result
}
