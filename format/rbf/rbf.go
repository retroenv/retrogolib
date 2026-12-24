package rbf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"slices"
)

// Values that the supported FPGA families share.
const (
	fillByte = 0xFF
	syncByte = 0x6A

	// frameCRCSize is the size of the little-endian CRC-16 at the end of a frame.
	frameCRCSize = 2

	crcInitOptions = 0xFFFF
	crcInitFrame   = 0xFE54
	crcPolynomial  = 0xA001
)

var (
	// ErrInvalid is returned for a file that is damaged or is not a valid bitstream.
	ErrInvalid = errors.New("invalid rbf")

	// ErrUnsupportedPart is returned for a valid header that does not match the EP4CE6.
	ErrUnsupportedPart = errors.New("unsupported fpga part")
)

// Family is an FPGA family that the package can parse.
type Family int

// The families that DetectFamily returns. The zero value is not a family.
const (
	FamilyCyclone2 Family = iota + 1 // Cyclone II, read with ParseCyclone2
	FamilyCyclone4                   // Cyclone IV E, read with ParseCyclone4
)

// Stats summarizes how much of the fabric a design configures. Set bits are a better measure of
// design size than compressed file size, but are not a logic element count.
type Stats struct {
	SetBits       int
	NonZeroFrames int
}

// String returns the name of the family.
func (f Family) String() string {
	switch f {
	case FamilyCyclone2:
		return "Cyclone II"
	case FamilyCyclone4:
		return "Cyclone IV E"
	default:
		return fmt.Sprintf("Family(%d)", int(f))
	}
}

// DetectFamily selects the parser for a file from the offset of the sync byte, which follows a preamble of
// 0xFF bytes. It does not validate the rest of the file and does not identify the part: the parser does
// this. It returns ErrInvalid if no supported family has a sync byte at that offset.
func DetectFamily(data []byte) (Family, error) {
	offset := slices.IndexFunc(data, func(value byte) bool {
		return value != fillByte
	})
	if offset < 0 || data[offset] != syncByte {
		return 0, fmt.Errorf("%w: no sync byte after the preamble", ErrInvalid)
	}

	switch offset {
	case c2SyncOffset:
		return FamilyCyclone2, nil
	case c4SyncOffset:
		return FamilyCyclone4, nil
	default:
		return 0, fmt.Errorf("%w: sync byte at offset %d does not match a supported family", ErrInvalid, offset)
	}
}

// measureFrames counts the set bits in consecutive frames of frameSize bytes, without the CRCs.
func measureFrames(frames []byte, frameSize int) Stats {
	var stats Stats
	for frame := range slices.Chunk(frames, frameSize) {
		setBits := 0
		for _, value := range frame[:frameSize-frameCRCSize] {
			setBits += bits.OnesCount8(value)
		}

		stats.SetBits += setBits
		if setBits > 0 {
			stats.NonZeroFrames++
		}
	}

	return stats
}

// frameCRCValid checks the data of a frame against the CRC at its end.
func frameCRCValid(frame []byte) bool {
	dataSize := len(frame) - frameCRCSize
	return crc16(frame[:dataSize], crcInitFrame) == binary.LittleEndian.Uint16(frame[dataSize:])
}

func isFill(data []byte) bool {
	for _, value := range data {
		if value != fillByte {
			return false
		}
	}

	return true
}

// crc16 is a reflected CRC-16 using polynomial 0xA001. With init 0xFFFF it is CRC-16/MODBUS.
func crc16(data []byte, init uint16) uint16 {
	crc := init
	for _, value := range data {
		crc ^= uint16(value)
		for range 8 {
			if crc&1 != 0 {
				crc = crc>>1 ^ crcPolynomial
			} else {
				crc >>= 1
			}
		}
	}

	return crc
}
