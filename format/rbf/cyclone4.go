package rbf

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// Cyclone4RawSize is the size of an uncompressed EP4CE6 bitstream in bytes.
const Cyclone4RawSize = c4PreambleSize + c4FrameCount*Cyclone4FrameSize + c4PostambleSize

// Layout of the CRC-protected fabric frames in an uncompressed EP4CE6 bitstream.
// Each frame holds its data followed by a little-endian CRC-16 of the data.
const (
	// Cyclone4FabricFrames is the number of fabric frames.
	Cyclone4FabricFrames = c4FrameCount - c4FirstFabricFrame

	// Cyclone4FabricOffset is the byte offset of the first fabric frame. Compression also
	// starts here: the bytes before it are stored as is.
	Cyclone4FabricOffset = c4PreambleSize + c4FirstFabricFrame*Cyclone4FrameSize

	// Cyclone4FrameDataSize is the number of data bytes in a frame.
	Cyclone4FrameDataSize = 208

	// Cyclone4FrameSize is the size of a frame in bytes, including the CRC.
	Cyclone4FrameSize = Cyclone4FrameDataSize + frameCRCSize
)

const (
	c4PreambleSize  = 32
	c4PostambleSize = 59
	c4FrameCount    = 1752

	// c4FirstFabricFrame is the first frame with a CRC. The preamble, header and periphery
	// frames come before it.
	c4FirstFabricFrame = 25

	c4SyncOffset       = c4PreambleSize
	c4OptionsOffset    = c4SyncOffset + 1
	c4OptionsSize      = 40
	c4OptionsCRCOffset = c4OptionsOffset + c4OptionsSize

	c4OptionLanes = 8

	c4LaneDesign = 0
	c4LanePart   = 1
	c4LaneLenLow = 2
	c4LaneLenTop = 3

	// c4PartSignature is lane 1 bits 0..31 on the measured EP4CE6 files, without bit 9. EP4CE10 is
	// reportedly the same die, so this may not distinguish the two.
	c4PartSignature = 0x078C05FF

	// c4PartSignatureMask excludes bit 9, whose meaning is unknown. One released EverDrive-N8 PRO
	// pack sets it, and all its fabric frame CRCs are valid.
	c4PartSignatureMask = 0xFFFFFFFF &^ (1 << 9)

	c4UncompressedFlagBit = 35

	c4LenLowShift  = 16
	c4LenTopMask   = 0x7F
	c4LenTopShift  = 24
	c4MaxLengthGap = 7

	// c4UncompressedLengthGap makes the field 4*(size-1).
	c4UncompressedLengthGap = 4
)

// Cyclone4Header holds the fields decoded from the option bytes of the first frame.
type Cyclone4Header struct {
	// Compressed reports whether the fabric frames are stored compressed.
	Compressed bool

	// DesignID is option lane 0, which differs per design. Its meaning is unknown.
	DesignID uint64

	// LengthField is the stream length stored in the header. It is 4*(size-1) for an uncompressed
	// file. On all measured compressed files it is twice the file's nibble count minus 5, not
	// counting a padding nibble.
	LengthField uint32
}

// Cyclone4Bitstream is a validated EP4CE6 bitstream, restored to its uncompressed form.
type Cyclone4Bitstream struct {
	Header Cyclone4Header

	// Padded reports whether the compressed stream ended in a padding nibble.
	Padded bool

	// TrailingBytes counts bytes after the end of the compressed stream that the header gives.
	TrailingBytes int

	raw []byte
}

// Frames returns all uncompressed frames, without the preamble and the postamble. Frame 0 holds the
// header. The frames before the fabric frames have no CRC. The caller must not modify it.
func (bs *Cyclone4Bitstream) Frames() []byte {
	return bs.raw[c4PreambleSize : len(bs.raw)-c4PostambleSize]
}

// Raw returns the uncompressed bitstream. The caller must not modify it. The first frame is kept
// as stored in the file, so a compressed file's flag and length field still describe the compressed
// form. Raw is therefore for analysis: it is not what Quartus would write, and ParseCyclone4 rejects it.
func (bs *Cyclone4Bitstream) Raw() []byte {
	return bs.raw
}

// Stats measures the fabric frames, excluding their CRCs.
func (bs *Cyclone4Bitstream) Stats() Stats {
	return measureFrames(bs.Frames()[c4FirstFabricFrame*Cyclone4FrameSize:], Cyclone4FrameSize)
}

// ParseCyclone4 validates a Cyclone IV E EP4CE6 rbf file and restores its uncompressed bitstream.
func ParseCyclone4(data []byte) (*Cyclone4Bitstream, error) {
	header, err := parseCyclone4Header(data)
	if err != nil {
		return nil, err
	}

	bs := &Cyclone4Bitstream{Header: header}
	if header.Compressed {
		stream := compressedSize(header)
		bs.TrailingBytes = len(data) - stream
		bs.raw, bs.Padded, err = decompressCyclone4(data[:stream])
		if err != nil {
			return nil, err
		}
	} else {
		if len(data) != Cyclone4RawSize {
			return nil, fmt.Errorf("%w: uncompressed size is %d, want %d", ErrInvalid, len(data), Cyclone4RawSize)
		}
		bs.raw = bytes.Clone(data)
	}

	if err := verifyCyclone4Payload(bs.raw); err != nil {
		return nil, err
	}
	return bs, nil
}

// Cyclone4FrameCRC returns the CRC that an EP4CE6 fabric frame stores for its data bytes.
func Cyclone4FrameCRC(data []byte) uint16 {
	return crc16(data, crcInitFrame)
}

// Cyclone4HeaderCRC returns the CRC that an EP4CE6 header stores for its option bytes.
func Cyclone4HeaderCRC(options []byte) uint16 {
	return crc16(options, crcInitOptions)
}

func parseCyclone4Header(data []byte) (Cyclone4Header, error) {
	if len(data) < Cyclone4FabricOffset {
		return Cyclone4Header{}, fmt.Errorf("%w: size %d is smaller than the %d byte header", ErrInvalid, len(data), Cyclone4FabricOffset)
	}
	if !isFill(data[:c4PreambleSize]) {
		return Cyclone4Header{}, fmt.Errorf("%w: preamble is not all 0x%02X", ErrInvalid, fillByte)
	}
	if data[c4SyncOffset] != syncByte {
		return Cyclone4Header{}, fmt.Errorf("%w: sync byte is 0x%02X, want 0x%02X", ErrInvalid, data[c4SyncOffset], syncByte)
	}

	options := data[c4OptionsOffset:c4OptionsCRCOffset]
	got := Cyclone4HeaderCRC(options)
	want := binary.LittleEndian.Uint16(data[c4OptionsCRCOffset:])
	if got != want {
		return Cyclone4Header{}, fmt.Errorf("%w: header crc is 0x%04X, want 0x%04X", ErrInvalid, got, want)
	}

	lanes := splitLanes(options)
	if signature := uint32(lanes[c4LanePart]); signature&c4PartSignatureMask != c4PartSignature {
		return Cyclone4Header{}, fmt.Errorf("%w: signature 0x%08X, want 0x%08X", ErrUnsupportedPart, signature, c4PartSignature)
	}

	header := Cyclone4Header{
		Compressed:  lanes[c4LanePart]>>c4UncompressedFlagBit&1 == 0,
		DesignID:    lanes[c4LaneDesign],
		LengthField: uint32(lanes[c4LaneLenLow]>>c4LenLowShift) | uint32(lanes[c4LaneLenTop]&c4LenTopMask)<<c4LenTopShift,
	}

	if !lengthFieldFits(header, len(data)) {
		return Cyclone4Header{}, fmt.Errorf("%w: length field %d does not fit file size %d", ErrInvalid, header.LengthField, len(data))
	}
	return header, nil
}

// lengthFieldFits checks the stored length against the file. A compressed file can be longer than its stream: one shipped
// file has bytes after it. Decompressing and the frame CRCs then show that the length is right. A compressed stream
// contains the header, which is not compressed, so a shorter stream is not valid.
func lengthFieldFits(header Cyclone4Header, size int) bool {
	if !header.Compressed {
		return int64(header.LengthField) == 4*int64(size)-c4UncompressedLengthGap
	}
	stream := compressedSize(header)
	return stream >= Cyclone4FabricOffset && stream <= size
}

// compressedSize returns the size of a compressed stream from its length field. The exact value depends on padding, and
// only gaps of 5 and 7 have been measured, so this takes the published range of 4 to 7, in which one size fits.
func compressedSize(header Cyclone4Header) int {
	return int((int64(header.LengthField) + c4MaxLengthGap) / 4)
}

// splitLanes reassembles option bytes into lanes: bit j of byte i is bit i of lane j.
func splitLanes(options []byte) [c4OptionLanes]uint64 {
	var lanes [c4OptionLanes]uint64
	for index, value := range options {
		for lane := range c4OptionLanes {
			lanes[lane] |= uint64(value>>lane&1) << index
		}
	}

	return lanes
}

// decompressCyclone4 restores a compressed file to its raw form. Only the data from Cyclone4FabricOffset on is
// compressed. It reports whether the stream ended in a padding nibble.
func decompressCyclone4(data []byte) ([]byte, bool, error) {
	raw := make([]byte, Cyclone4RawSize)
	copy(raw, data[:Cyclone4FabricOffset])

	reader := nibbleReader{data: data[Cyclone4FabricOffset:]}
	if _, err := reader.decode(raw[Cyclone4FabricOffset:]); err != nil {
		return nil, false, fmt.Errorf("%w: decompressing: %w", ErrInvalid, err)
	}
	padded, err := reader.finish()
	if err != nil {
		return nil, false, fmt.Errorf("%w: decompressing: %w", ErrInvalid, err)
	}
	return raw, padded, nil
}

func verifyCyclone4Payload(raw []byte) error {
	if !isFill(raw[len(raw)-c4PostambleSize:]) {
		return fmt.Errorf("%w: postamble is not all 0x%02X", ErrInvalid, fillByte)
	}

	failed := 0
	first := 0
	for frame := c4FirstFabricFrame; frame < c4FrameCount; frame++ {
		offset := c4PreambleSize + frame*Cyclone4FrameSize
		if frameCRCValid(raw[offset : offset+Cyclone4FrameSize]) {
			continue
		}
		if failed == 0 {
			first = frame
		}

		failed++
	}

	if failed > 0 {
		return fmt.Errorf("%w: crc failed on %d of %d fabric frames, first is frame %d", ErrInvalid, failed, Cyclone4FabricFrames, first)
	}
	return nil
}
