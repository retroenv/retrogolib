package cartridge

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	chrROMSizeUnit = 8 * 1024
	prgROMSizeUnit = 16 * 1024
)

const (
	verticalMirroringFlag = 1 << iota
	batteryFlag
	trainerFlag
	fourScreenFlag
)

var iNESFileMagic = [4]byte{'N', 'E', 'S', 0x1a}

// LoadFile loads an iNES or NES 2.0 file.
// NES 2.0 ROM areas larger than 64 MiB are not supported.
func LoadFile(reader io.Reader) (*Cartridge, error) {
	var header header
	if err := binary.Read(reader, binary.LittleEndian, &header); err != nil {
		return nil, fmt.Errorf("reading header: %w", err)
	}

	if header.Magic != iNESFileMagic {
		return nil, errors.New("invalid file header magic")
	}

	if header.Control2&0x0C == 0x08 {
		return loadNES2(reader, header)
	}

	mapper := uint16(mergeNibbles(highNibble(header.Control2), highNibble(header.Control1)))

	mirror := MirrorMode(header.Control1 & verticalMirroringFlag)

	// Four-screen mirroring takes precedence over the horizontal/vertical bit.
	if header.Control1&fourScreenFlag != 0 {
		mirror = Mirror4
	}

	battery := (header.Control1 & batteryFlag) >> 1

	var trainer []byte
	if header.Control1&trainerFlag != 0 {
		trainer = make([]byte, 512)
		if _, err := io.ReadFull(reader, trainer); err != nil {
			return nil, fmt.Errorf("reading trainer: %w", err)
		}
	}

	prg := make([]byte, int(header.NumPRG)*prgROMSizeUnit)
	if _, err := io.ReadFull(reader, prg); err != nil {
		return nil, fmt.Errorf("reading PRG: %w", err)
	}

	var chr []byte
	if header.NumCHR > 0 {
		chr = make([]byte, int(header.NumCHR)*chrROMSizeUnit)
		if _, err := io.ReadFull(reader, chr); err != nil {
			return nil, fmt.Errorf("reading CHR: %w", err)
		}
	}

	return &Cartridge{
		PRG:         prg,
		CHR:         chr,
		RAM:         header.NumRAM,
		Trainer:     trainer,
		Mapper:      mapper,
		Mirror:      mirror,
		Battery:     battery,
		VideoFormat: header.VideoFormat,
	}, nil
}

// LoadBuffer loads an raw binary buffer.
func LoadBuffer(reader io.Reader) (*Cartridge, error) {
	b, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("reading PRG: %w", err)
	}

	size := len(b) / prgROMSizeUnit
	if len(b)%prgROMSizeUnit != 0 {
		size++
	}

	size *= prgROMSizeUnit

	prg := make([]byte, size)
	copy(prg, b)

	return &Cartridge{
		PRG:         prg,
		CHR:         make([]byte, 8192),
		RAM:         0,
		Trainer:     nil,
		Mapper:      0,
		Mirror:      MirrorVertical,
		Battery:     0,
		VideoFormat: 0,
	}, nil
}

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
