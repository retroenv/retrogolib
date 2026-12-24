package rbf

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// The Cyclone II EP2C5 container layout, measured from the Quartus II 13.0sp1
// control builds and the shipped OpenFirmware releases. The sizes are fixed per
// part.
const (
	c2SyncOffset = 0x10

	// The option word starts with the sync byte and is stored 3 times.
	c2OptionSize   = 9
	c2OptionCopies = 3
	c2LengthOffset = 5 // Offset of the length field in the option word

	// One 0x00 byte and fill bytes follow the option words.
	c2ZeroOffset = c2SyncOffset + c2OptionCopies*c2OptionSize
	c2FillEnd    = 0x4C

	c2HeaderCRCStart  = 0x4D
	c2HeaderCRCOffset = 0x75
	c2FillerOffset    = 0x77
	c2DataOffset      = 0xC6
	c2FillerSize      = c2DataOffset - c2FillerOffset
	c2FillerByte      = 0x01
	c2PostambleSize   = 36

	// c2MaxDecodedFiller is the largest filler that the search for the first
	// frame in a decoded stream accepts.
	c2MaxDecodedFiller = 128

	// One frame is 120 data bytes and a 2-byte check word. The first 24 raw
	// frames are 6 physical CFF frames with every byte sent 4 times.
	c2FrameSize        = 120 + frameCRCSize
	c2FrameCount       = 1295
	c2FramesSize       = c2FrameCount * c2FrameSize
	c2CFFFrames        = 6
	c2CFFCopies        = 4
	c2FirstFabricFrame = c2CFFFrames * c2CFFCopies

	// c2TotalSize is the size of an uncompressed EP2C5 bitstream in bytes.
	c2TotalSize = c2DataOffset + c2FramesSize + c2PostambleSize
)

// Cyclone2Header holds the fields decoded from the option words.
type Cyclone2Header struct {
	// Compressed reports whether the file stored the frame region compressed.
	Compressed bool

	// LengthField is the 32-bit little-endian value at 0x15. For an
	// uncompressed file it is 8 times the file size. The compressed value is
	// not fully established: cpf writes 8 times the file size, the shipped
	// release files write 8 times the unpadded size plus 84 or 88.
	LengthField uint32
}

// Cyclone2Bitstream is a validated Cyclone II EP2C5 bitstream, restored to its
// uncompressed form.
type Cyclone2Bitstream struct {
	Header Cyclone2Header

	// filler is the decoded region between the header CRC and the first frame.
	// An uncompressed file stores 79 bytes of 0x01. The compressed stream
	// decodes a slightly different dummy region, which the device does not
	// check, so it is not validated here.
	filler []byte

	// frames is the frame region, c2FramesSize bytes, stored as the device
	// sees it (the first 24 raw frames keep their 4x byte replication).
	frames []byte
}

// Filler returns the decoded region between the header CRC and the first frame.
// The caller must not modify it.
func (bs *Cyclone2Bitstream) Filler() []byte {
	return bs.filler
}

// Frames returns all uncompressed frames with their CRCs, without the header,
// the filler and the postamble. The caller must not modify it.
func (bs *Cyclone2Bitstream) Frames() []byte {
	return bs.frames
}

// Stats measures the fabric frames, excluding their CRCs.
func (bs *Cyclone2Bitstream) Stats() Stats {
	return measureFrames(bs.frames[c2FirstFabricFrame*c2FrameSize:], c2FrameSize)
}

// ParseCyclone2 validates a Cyclone II EP2C5 rbf file and restores its
// uncompressed frame region. The result does not keep a reference to data.
func ParseCyclone2(data []byte) (*Cyclone2Bitstream, error) {
	header, err := parseCyclone2Header(data)
	if err != nil {
		return nil, err
	}

	postamble := len(data) - c2PostambleSize
	if !isFill(data[postamble:]) {
		return nil, fmt.Errorf("%w: postamble is not all 0x%02X", ErrInvalid, fillByte)
	}

	bs := &Cyclone2Bitstream{Header: header}
	payload := data[c2FillerOffset:postamble]
	if header.Compressed {
		bs.filler, bs.frames, err = expandCyclone2(payload)
	} else {
		bs.filler, bs.frames, err = splitCyclone2(payload)
	}

	if err != nil {
		return nil, err
	}
	return bs, nil
}

// parseCyclone2Header checks the preamble, the option words and the header
// checks that the target can enforce.
func parseCyclone2Header(data []byte) (Cyclone2Header, error) {
	if len(data) < c2FillerOffset {
		return Cyclone2Header{}, fmt.Errorf("%w: size %d is smaller than the option header", ErrInvalid, len(data))
	}
	if !isFill(data[:c2SyncOffset]) {
		return Cyclone2Header{}, fmt.Errorf("%w: preamble is not all 0x%02X", ErrInvalid, fillByte)
	}

	options := data[c2SyncOffset:c2ZeroOffset]
	option := options[:c2OptionSize]
	if option[0] != syncByte {
		return Cyclone2Header{}, fmt.Errorf("%w: sync byte is 0x%02X, want 0x%02X", ErrInvalid, option[0], syncByte)
	}
	if !bytes.Equal(options, bytes.Repeat(option, c2OptionCopies)) {
		return Cyclone2Header{}, fmt.Errorf("%w: the three option words differ", ErrInvalid)
	}
	if data[c2ZeroOffset] != 0 || !isFill(data[c2ZeroOffset+1:c2FillEnd]) {
		return Cyclone2Header{}, fmt.Errorf("%w: option region after the sync is not 0x00 plus 0x%02X fill", ErrInvalid, fillByte)
	}

	header := Cyclone2Header{
		Compressed:  option[1]&1 == 0,
		LengthField: binary.LittleEndian.Uint32(option[c2LengthOffset:]),
	}
	if header.Compressed {
		if len(data) < c2DataOffset+c2PostambleSize {
			return Cyclone2Header{}, fmt.Errorf("%w: size %d is smaller than the compressed minimum", ErrInvalid, len(data))
		}
		return header, nil
	}

	if len(data) != c2TotalSize {
		return Cyclone2Header{}, fmt.Errorf("%w: uncompressed size is %d, want %d", ErrInvalid, len(data), c2TotalSize)
	}
	if header.LengthField != 8*c2TotalSize {
		return Cyclone2Header{}, fmt.Errorf("%w: length field is %d, want %d", ErrInvalid, header.LengthField, 8*c2TotalSize)
	}

	got := crc16(data[c2HeaderCRCStart:c2HeaderCRCOffset], crcInitOptions)
	want := binary.LittleEndian.Uint16(data[c2HeaderCRCOffset:])
	if got != want {
		return Cyclone2Header{}, fmt.Errorf("%w: header crc is 0x%04X, want 0x%04X", ErrInvalid, got, want)
	}

	return header, nil
}

// splitCyclone2 validates the region between the header and the postamble of an
// uncompressed file and returns copies of its filler and its frame region.
func splitCyclone2(payload []byte) (filler, frames []byte, err error) {
	filler = payload[:c2FillerSize]
	for _, value := range filler {
		if value != c2FillerByte {
			return nil, nil, fmt.Errorf("%w: filler byte is 0x%02X, want 0x%02X", ErrInvalid, value, c2FillerByte)
		}
	}

	frames = payload[c2FillerSize:]
	if err := verifyCyclone2Frames(frames); err != nil {
		return nil, nil, err
	}
	return bytes.Clone(filler), bytes.Clone(frames), nil
}

// expandCyclone2 decompresses the nibble-coded region and splits it into the
// filler and the frame region. The decoded filler is dummy data whose length
// varies, so the frame region is the suffix whose frame check words validate.
func expandCyclone2(payload []byte) (filler, frames []byte, err error) {
	out := make([]byte, c2MaxDecodedFiller+c2FramesSize)
	reader := nibbleReader{data: payload}
	// A filler below the maximum makes the stream end before out is full, so the
	// error is expected. The frame check words show whether the data is complete.
	size, _ := reader.decode(out)

	for offset := range size - c2FramesSize + 1 {
		candidate := out[offset : offset+c2FramesSize]
		if verifyCyclone2Frames(candidate) == nil {
			return out[:offset], candidate, nil
		}
	}

	return nil, nil, fmt.Errorf("%w: no frame offset in the decoded region validates", ErrInvalid)
}

// verifyCyclone2Frames checks the check word of every frame in a region of
// c2FramesSize bytes, collapsing the first six physical frames from their 4x
// byte replication.
func verifyCyclone2Frames(frames []byte) error {
	for frame := range c2CFFFrames {
		start := frame * c2CFFCopies * c2FrameSize
		var collapsed [c2FrameSize]byte
		for index := range collapsed {
			offset := start + c2CFFCopies*index
			copies := [c2CFFCopies]byte(frames[offset : offset+c2CFFCopies])
			value := copies[0]
			if copies != [c2CFFCopies]byte{value, value, value, value} {
				return fmt.Errorf("%w: copies differ at byte %d of cff frame %d", ErrInvalid, index, frame)
			}
			collapsed[index] = value
		}

		if !frameCRCValid(collapsed[:]) {
			return fmt.Errorf("%w: crc failed on cff frame %d", ErrInvalid, frame)
		}
	}

	for frame := c2FirstFabricFrame; frame < c2FrameCount; frame++ {
		offset := frame * c2FrameSize
		if !frameCRCValid(frames[offset : offset+c2FrameSize]) {
			return fmt.Errorf("%w: crc failed on frame %d", ErrInvalid, frame)
		}
	}

	return nil
}
