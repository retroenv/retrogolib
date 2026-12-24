package cartridge

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// HeaderSize is the length of an iNES or NES 2.0 header in bytes.
const HeaderSize = 16

// Bits 2 and 3 of header byte 7 identify the header format.
const (
	formatMask = 0x0c
	formatNES2 = 0x08
)

// Header contains the mapper and ROM sizes from an iNES or NES 2.0 header.
// PRGSize and CHRSize are in bytes. Exponents above 60 have a limit of 60.
type Header struct {
	NES2 bool

	MapperID  uint16
	Submapper byte // Zero for iNES.

	Battery bool
	CHRSize uint64
	PRGSize uint64
}

// ParseHeader reads the header at the start of data and ignores the bytes after it.
// It returns false if the header is too short or has no NES signature.
func ParseHeader(data []byte) (Header, bool) {
	if len(data) < HeaderSize {
		return Header{}, false
	}

	raw, err := readHeader(bytes.NewReader(data[:HeaderSize]))
	if err != nil {
		return Header{}, false
	}

	var prgHigh, chrHigh byte
	if raw.isNES2() {
		prgHigh = raw.VideoFormat & 15
		chrHigh = raw.VideoFormat >> 4
	}

	return Header{
		NES2: raw.isNES2(),

		MapperID:  raw.mapper(),
		Submapper: raw.submapper(),

		Battery: raw.Control1&batteryFlag != 0,
		CHRSize: romSize(raw.NumCHR, chrHigh, chrROMSizeUnit),
		PRGSize: romSize(raw.NumPRG, prgHigh, prgROMSizeUnit),
	}, true
}

// header is the binary file layout. Do not change the field order.
type header struct {
	Magic       [4]byte // iNES magic number
	NumPRG      byte    // number of PRG-ROM banks (16KB each)
	NumCHR      byte    // number of CHR-ROM banks (8KB each)
	Control1    byte    // control bits
	Control2    byte    // control bits
	NumRAM      byte    // PRG-RAM size (x 8KB)
	VideoFormat byte    // 0 NTSC, 1 PAL
	Reserved    [6]byte // unused padding
}

func (h header) isNES2() bool {
	return h.Control2&formatMask == formatNES2
}

func (h header) mapper() uint16 {
	id := uint16(h.Control1>>4 | h.Control2&0xf0)
	if h.isNES2() {
		id |= uint16(h.NumRAM&15) << 8
	}

	return id
}

func (h header) submapper() byte {
	if h.isNES2() {
		return h.NumRAM >> 4
	}
	return 0
}

func readHeader(reader io.Reader) (header, error) {
	var h header
	if err := binary.Read(reader, binary.LittleEndian, &h); err != nil {
		return header{}, fmt.Errorf("reading header: %w", err)
	}
	if h.Magic != iNESFileMagic {
		return header{}, errors.New("invalid file header magic")
	}
	if h.isNES2() {
		return h, nil
	}

	// In old iNES files, text such as "DiskDude!" can start at byte 7.
	// Nonzero format bits or nonzero bytes 12-15 identify these files.
	// See https://www.nesdev.org/wiki/INES#Variant_comparison.
	if h.Control2&formatMask != 0 || [4]byte(h.Reserved[2:]) != [4]byte{} {
		h.Control2 = 0
		h.NumRAM = 0
		h.VideoFormat = 0
	}

	h.VideoFormat &= 1

	return h, nil
}

// romSize returns the ROM size in bytes. If the high value is 15, the low value
// contains exponent E in bits 2 to 7 and multiplier M in bits 0 and 1.
// The size is then 2^E * (2*M+1) bytes.
// The exponent limit of 60 prevents a uint64 overflow.
func romSize(low, high byte, unit uint64) uint64 {
	if high == 0x0f {
		return uint64(1) << min(low>>2, 60) * (uint64(low&3)*2 + 1)
	}

	return (uint64(high)<<8 | uint64(low)) * unit
}
