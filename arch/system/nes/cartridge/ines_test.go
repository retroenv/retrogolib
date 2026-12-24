package cartridge

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestLoadFile(t *testing.T) {
	rom := testRom()
	reader := bytes.NewReader(rom)

	cart, err := LoadFile(reader)
	assert.NoError(t, err)

	assert.Equal(t, 0x80, cart.PRG[0])
	assert.Equal(t, 0x81, cart.CHR[0])
	assert.Equal(t, 0, cart.Mapper)
	assert.Equal(t, 1, cart.Mirror)
	assert.Equal(t, 0, cart.Battery)
}

func TestCartridgeSave(t *testing.T) {
	c := New()
	c.PRG[0] = 0x80 // marker
	c.CHR[0] = 0x81 // marker

	var buf bytes.Buffer
	assert.NoError(t, c.Save(&buf))

	rom := testRom()
	b := buf.Bytes()
	assert.Equal(t, rom, b)
}

func TestLoadBuffer(t *testing.T) {
	// test a small buffer
	buf := []byte{0x60}
	reader := bytes.NewReader(buf)

	cart, err := LoadBuffer(reader)
	assert.NoError(t, err)
	assert.Equal(t, 0x60, cart.PRG[0])

	// test a large buffer
	buf = make([]byte, 16384+1000)
	buf[0] = 0x60
	reader = bytes.NewReader(buf)

	cart, err = LoadBuffer(reader)
	assert.NoError(t, err)
	assert.Equal(t, 0x60, cart.PRG[0])
}

func TestInvalidROM(t *testing.T) {
	t.Parallel()

	// Test empty file
	reader := bytes.NewReader([]byte{})
	_, err := LoadFile(reader)
	assert.ErrorContains(t, err, "reading header")

	// Test invalid magic
	invalidRom := make([]byte, 0, 16)
	invalidRom = append(invalidRom, []byte{0x4E, 0x45, 0x53, 0x00}...) // Invalid magic
	invalidRom = append(invalidRom, []byte{2, 1, 1, 0, 0}...)
	invalidRom = append(invalidRom, make([]byte, 7)...) // padding

	reader = bytes.NewReader(invalidRom)
	_, err = LoadFile(reader)
	assert.ErrorContains(t, err, "magic")
}

func TestCartridgeProperties(t *testing.T) {
	t.Parallel()

	// Test cartridge with different properties
	rom := make([]byte, 0, 4+5+7+16384)
	rom = append(rom, iNESFileMagic[:]...)
	rom = append(rom, []byte{1, 0, 0x02, 0x08, 0}...) // prg=1, chr=0, mapper=0, mirror=vertical, battery=1
	rom = append(rom, make([]byte, 7)...)             // padding
	rom = append(rom, make([]byte, 16384)...)         // PRG ROM

	reader := bytes.NewReader(rom)
	cart, err := LoadFile(reader)
	assert.NoError(t, err)

	assert.Equal(t, 0, cart.Mapper)
	assert.Equal(t, 0, cart.Mirror) // 0 means horizontal mirroring in the control byte
	assert.Equal(t, 1, cart.Battery)
	assert.Len(t, cart.PRG, 16384)
	assert.Len(t, cart.CHR, 0) // No CHR ROM
}

func TestLoadFileNES2Mapper(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		control1   byte
		control2   byte
		numRAM     byte
		wantMapper uint16
	}{
		{
			name:       "nes 2 uses byte 8 low nibble as mapper bits 8-11",
			control1:   0xA0,
			control2:   0xB8,
			numRAM:     0x0C,
			wantMapper: 0xCBA,
		},
		{
			name:       "ines ignores byte 8 low nibble for mapper",
			control1:   0xA0,
			control2:   0xB0,
			numRAM:     0x0C,
			wantMapper: 0x0BA,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := make([]byte, 0, 16+16384)
			rom = append(rom, iNESFileMagic[:]...)
			rom = append(rom, []byte{1, 0, tt.control1, tt.control2, tt.numRAM}...)
			rom = append(rom, make([]byte, 7)...)
			rom = append(rom, make([]byte, 16384)...)

			cart, err := LoadFile(bytes.NewReader(rom))
			assert.NoError(t, err)
			assert.Equal(t, tt.wantMapper, cart.Mapper)
		})
	}
}

func TestSaveLoadRoundtripNES2Mapper(t *testing.T) {
	t.Parallel()

	original := New()
	original.Mapper = 0xCBA

	var buf bytes.Buffer
	assert.NoError(t, original.Save(&buf))

	rom := buf.Bytes()
	assert.Equal(t, byte(0x08), rom[7]&0x0C)
	assert.Equal(t, byte(0x0C), rom[8]&0x0F)

	loaded, err := LoadFile(bytes.NewReader(rom))
	assert.NoError(t, err)
	assert.Equal(t, original.Mapper, loaded.Mapper)
	assert.Equal(t, byte(0), loaded.RAM, "RAM should not contain mapper bits")
}

func TestNewCartridge(t *testing.T) {
	t.Parallel()

	cart := New()
	assert.NotNil(t, cart)
	assert.Equal(t, 0, cart.Mapper)
	assert.Equal(t, MirrorVertical, cart.Mirror) // Default is vertical
	assert.Equal(t, 0, cart.Battery)

	// Check default sizes
	assert.Len(t, cart.PRG, 32768) // Default PRG size
	assert.Len(t, cart.CHR, 8192)  // Default CHR size
}

func TestSaveLoadRoundtrip(t *testing.T) {
	t.Parallel()

	// Create original cartridge with specific data
	original := New()
	original.Mapper = 1
	original.Mirror = MirrorHorizontal
	original.Battery = 1

	// Add some test data
	original.PRG[0] = 0xAA
	original.PRG[100] = 0xBB
	original.CHR[0] = 0xCC
	original.CHR[50] = 0xDD

	// Save to buffer
	var buf bytes.Buffer
	assert.NoError(t, original.Save(&buf))

	// Load from buffer
	reader := bytes.NewReader(buf.Bytes())
	loaded, err := LoadFile(reader)
	assert.NoError(t, err)

	// Verify properties match
	assert.Equal(t, original.Mapper, loaded.Mapper)
	assert.Equal(t, original.Mirror, loaded.Mirror)
	assert.Equal(t, original.Battery, loaded.Battery)

	// Verify data matches
	assert.Equal(t, original.PRG[0], loaded.PRG[0])
	assert.Equal(t, original.PRG[100], loaded.PRG[100])
	assert.Equal(t, original.CHR[0], loaded.CHR[0])
	assert.Equal(t, original.CHR[50], loaded.CHR[50])
}

func TestSaveLoadRoundtripHeaderFlags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		mirror       MirrorMode
		hasTrainer   bool
		controlFlags byte
	}{
		{name: "horizontal", mirror: MirrorHorizontal},
		{name: "vertical", mirror: MirrorVertical, controlFlags: 0x01},
		{name: "four screen", mirror: Mirror4, controlFlags: 0x08},
		{name: "trainer", mirror: MirrorHorizontal, hasTrainer: true, controlFlags: 0x04},
		{name: "four screen with trainer", mirror: Mirror4, hasTrainer: true, controlFlags: 0x0C},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			original := New()
			original.Mirror = tt.mirror
			if tt.hasTrainer {
				original.Trainer = make([]byte, 512)
			}

			var buf bytes.Buffer
			assert.NoError(t, original.Save(&buf))
			assert.Equal(t, tt.controlFlags, buf.Bytes()[6]&0x0F)

			loaded, err := LoadFile(bytes.NewReader(buf.Bytes()))
			assert.NoError(t, err)
			assert.Equal(t, tt.mirror, loaded.Mirror)
			assert.Len(t, loaded.Trainer, len(original.Trainer))
		})
	}
}

func testRom() []byte {
	prg := make([]byte, 2*16384)
	prg[0] = 0x80 // marker

	chr := make([]byte, 8192)
	chr[0] = 0x81 // marker

	b := make([]byte, 0, 16+len(prg)+len(chr))
	b = append(b, iNESFileMagic[:]...)
	b = append(b, []byte{2, 1, 1, 0, 0}...)       // prg, chr, control 1, control 2, ram
	b = append(b, []byte{0, 0, 0, 0, 0, 0, 0}...) // reserved/padding
	b = append(b, prg...)
	b = append(b, chr...)

	return b
}

// Byte 9 of an iNES header has only the TV system in bit 0. The other bits are
// reserved. The loader must not give them to VideoFormat, or Save writes a
// different format or fails.
func TestLoadFileIgnoresReservedVideoBits(t *testing.T) {
	for _, flags := range []byte{0x02, 0x03, 0xFE} {
		data := make([]byte, 16+16384)
		copy(data, []byte{'N', 'E', 'S', 0x1a, 1})
		data[9] = flags

		cart, err := LoadFile(bytes.NewReader(data))
		assert.NoError(t, err)
		assert.Equal(t, flags&1, cart.VideoFormat)

		header, err := cart.HeaderBytes()
		assert.NoError(t, err)
		assert.Equal(t, byte(0), header[7]&0x0C, "header must stay iNES")
		assert.Equal(t, flags&1, header[9])
	}
}

// TestLoadFileArchaicHeader checks that a header with "DiskDude!" in bytes
// 7-15 gives the mapper of byte 6 and ignores bytes 7-9.
func TestLoadFileArchaicHeader(t *testing.T) {
	data := make([]byte, 16+16384+8192)
	copy(data, []byte{'N', 'E', 'S', 0x1a, 1, 1, 0x41})
	copy(data[7:], "DiskDude!")

	cart, err := LoadFile(bytes.NewReader(data))
	assert.NoError(t, err)
	assert.Equal(t, uint16(4), cart.Mapper)
	assert.Equal(t, uint8(0), cart.RAM)
	assert.Equal(t, uint8(0), cart.VideoFormat)
	assert.Equal(t, MirrorVertical, cart.Mirror)
}

// TestLoadFileArchaicFormatBits checks the format bits 2 and 3 of byte 7 when
// bytes 12-15 are zero. Only the value 0 is iNES and only the value 8 is NES 2.0.
// The loader used byte 7 as the high mapper nibble for the values 4 and 12.
func TestLoadFileArchaicFormatBits(t *testing.T) {
	for _, flags := range []byte{0x44, 0x4C} {
		data := make([]byte, HeaderSize+prgROMSizeUnit)
		copy(data, []byte{'N', 'E', 'S', 0x1a, 1, 0, 0x41, flags, 2, 1})

		header, ok := ParseHeader(data)
		assert.True(t, ok)
		assert.False(t, header.NES2)
		assert.Equal(t, uint16(4), header.MapperID)

		cart, err := LoadFile(bytes.NewReader(data))
		assert.NoError(t, err)
		assert.Equal(t, uint16(4), cart.Mapper)
		assert.Equal(t, uint8(0), cart.RAM)
		assert.Equal(t, uint8(0), cart.VideoFormat)
	}
}
