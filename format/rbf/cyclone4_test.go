package rbf

import (
	"bytes"
	"encoding/binary"
	"math/bits"
	"math/rand"
	"slices"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

const (
	// Values spelled out rather than taken from the implementation constants, so that a wrong
	// constant fails here.
	wantRawSize = 368011
	wantCoded   = 5282

	// The option bytes follow the 32 preamble bytes and the sync byte. Their CRC follows them.
	wantOptions    = 33
	wantOptionsCRC = 73
)

func TestRawSizeMatchesDocumentedLayout(t *testing.T) {
	t.Parallel()
	assert.Equal(t, wantRawSize, Cyclone4RawSize)
	assert.Equal(t, wantCoded, Cyclone4FabricOffset)
	assert.Equal(t, 1727, Cyclone4FabricFrames)
	assert.Equal(t, 208, Cyclone4FrameDataSize)
	assert.Equal(t, 210, Cyclone4FrameSize)
}

func TestCRC16RealFrame(t *testing.T) {
	t.Parallel()
	// Frame 36 of the official system pack, the sparsest frame in it, as a small readable check
	// of the frame CRC init value.
	frame := make([]byte, 208)
	frame[130] = 0x40
	assert.Equal(t, uint16(0x5DCA), Cyclone4FrameCRC(frame))
}

func TestParseCyclone4SyntheticRoundTrip(t *testing.T) {
	t.Parallel()
	raw := syntheticRaw()
	for _, tt := range []struct {
		name      string
		padNibble bool
	}{
		{name: "unpadded"},
		{name: "padded", padNibble: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			bitstream, err := ParseCyclone4(compress(t, raw, tt.padNibble))
			assert.NoError(t, err)
			assert.Equal(t, tt.padNibble, bitstream.Padded)
			// The header differs: compress stores the length field there.
			assert.Equal(t, raw[wantCoded:], bitstream.Raw()[wantCoded:])
		})
	}
}

// A demo's BAD_APPLE.RBF has bytes after its stream. Frame CRCs still cover everything the stream decodes to.
func TestParseCyclone4AllowsBytesAfterTheStream(t *testing.T) {
	t.Parallel()
	data := compress(t, syntheticRaw(), false)
	whole, err := ParseCyclone4(data)
	assert.NoError(t, err)
	assert.Equal(t, 0, whole.TrailingBytes)

	trailing := []byte{0x12, 0x34, 0x56}
	bitstream, err := ParseCyclone4(append(bytes.Clone(data), trailing...))
	assert.NoError(t, err)
	assert.Len(t, trailing, bitstream.TrailingBytes)
	assert.Equal(t, whole.Raw(), bitstream.Raw())
}

// The parser compared all 32 signature bits, so it rejected a released EverDrive-N8 PRO pack with the signature
// 0x078C07FF. It now ignores bit 9 and still checks the other bits.
func TestParseCyclone4IgnoresOnlySignatureBit9(t *testing.T) {
	t.Parallel()
	valid := compress(t, syntheticRaw(), false)
	for bit := range 32 {
		data := bytes.Clone(valid)
		data[wantOptions+bit] ^= 1 << 1
		updateOptionsCRC(data)

		_, err := ParseCyclone4(data)
		if bit == 9 {
			assert.NoError(t, err)
			continue
		}
		assert.ErrorIs(t, err, ErrUnsupportedPart)
	}
}

func TestParseCyclone4RejectsAFileCutShort(t *testing.T) {
	t.Parallel()
	data := compress(t, syntheticRaw(), false)
	_, err := ParseCyclone4(data[:len(data)-1])
	assert.ErrorIs(t, err, ErrInvalid)
}

func TestParseCyclone4Uncompressed(t *testing.T) {
	t.Parallel()
	raw := syntheticRaw()
	setOption(raw, 1, 35, 1)
	// Measured on real uncompressed files: 4*(368011-1).
	setLengthField(raw, 1472040)
	updateOptionsCRC(raw)

	bitstream, err := ParseCyclone4(raw)
	assert.NoError(t, err)
	assert.False(t, bitstream.Header.Compressed)
	assert.Equal(t, raw, bitstream.Raw())
	assert.Equal(t, raw[32:32+1752*210], bitstream.Frames())
}

func TestParseCyclone4UncompressedRejectsWrongLength(t *testing.T) {
	t.Parallel()
	raw := syntheticRaw()
	setOption(raw, 1, 35, 1)
	setLengthField(raw, 1472041)
	updateOptionsCRC(raw)

	_, err := ParseCyclone4(raw)
	assert.ErrorIs(t, err, ErrInvalid)
	assert.ErrorContains(t, err, "length field")
}

type damageCase struct {
	name    string
	mutate  func([]byte) []byte
	wantErr error
	message string
}

func damageCases() []damageCase {
	return []damageCase{
		{name: "empty", mutate: func([]byte) []byte { return nil }, wantErr: ErrInvalid, message: "header"},
		{
			name:    "preamble",
			mutate:  func(d []byte) []byte { d[0] = 0; return d },
			wantErr: ErrInvalid,
			message: "preamble",
		},
		{
			name:    "sync",
			mutate:  func(d []byte) []byte { d[32] = 0; return d },
			wantErr: ErrInvalid,
			message: "sync",
		},
		{
			name:    "option bit",
			mutate:  func(d []byte) []byte { d[wantOptions] ^= 1; return d },
			wantErr: ErrInvalid,
			message: "header crc",
		},
		{
			name: "other part",
			mutate: func(d []byte) []byte {
				setOption(d, 1, 0, 0)
				updateOptionsCRC(d)
				return d
			},
			wantErr: ErrUnsupportedPart,
			message: "signature",
		},
		{
			// The length field gives a stream that ends in the header.
			name: "short length field",
			mutate: func(d []byte) []byte {
				setLengthField(d, 4*(wantCoded-1)-5)
				updateOptionsCRC(d)
				return d
			},
			wantErr: ErrInvalid,
			message: "length field",
		},
		{
			name:    "truncated",
			mutate:  func(d []byte) []byte { return d[:len(d)-1] },
			wantErr: ErrInvalid,
			message: "length field",
		},
		{
			name: "payload bit",
			mutate: func(d []byte) []byte {
				d[len(d)/2] ^= 0x10
				return d
			},
			wantErr: ErrInvalid,
			message: "",
		},
	}
}

func TestParseCyclone4RejectsDamage(t *testing.T) {
	t.Parallel()
	valid := compress(t, syntheticRaw(), false)

	for _, tt := range damageCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := tt.mutate(bytes.Clone(valid))
			_, err := ParseCyclone4(data)
			assert.ErrorIs(t, err, tt.wantErr)
			if tt.message != "" {
				assert.ErrorContains(t, err, tt.message)
			}
		})
	}
}

func TestParseCyclone4UncompressedRejectsDamage(t *testing.T) {
	t.Parallel()
	valid := syntheticRaw()
	setOption(valid, 1, 35, 1)
	setLengthField(valid, 1472040)
	updateOptionsCRC(valid)

	tests := []struct {
		name    string
		mutate  func([]byte) []byte
		message string
	}{
		{"size", func(d []byte) []byte {
			// The length field agrees with the file size, so that the fixed size is what fails.
			setLengthField(d, 4*(wantRawSize-2))
			updateOptionsCRC(d)
			return d[:len(d)-1]
		}, "uncompressed size"},
		{"postamble", func(d []byte) []byte { d[len(d)-1] = 0; return d }, "postamble"},
		{"two frames", func(d []byte) []byte {
			d[wantCoded+2*210] ^= 1
			d[wantCoded+1726*210+209] ^= 1
			return d
		}, "crc failed on 2 of 1727 fabric frames, first is frame 27"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseCyclone4(tt.mutate(bytes.Clone(valid)))
			assert.ErrorIs(t, err, ErrInvalid)
			assert.ErrorContains(t, err, tt.message)
		})
	}
}

func TestParseCyclone4RejectsBadStream(t *testing.T) {
	t.Parallel()
	valid := compress(t, syntheticRaw(), false)

	tests := []struct {
		name    string
		size    int
		message string
	}{
		{"short", len(valid) - 1, "reading"},
		{"long", len(valid) + 1, "unexpected nibbles"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// The length field agrees with the file size, so that the stream is what fails.
			data := append(bytes.Clone(valid), 0)[:tt.size]
			setLengthField(data, uint32(4*tt.size-5))
			updateOptionsCRC(data)

			_, err := ParseCyclone4(data)
			assert.ErrorIs(t, err, ErrInvalid)
			assert.ErrorContains(t, err, tt.message)
		})
	}
}

func TestCyclone4Stats(t *testing.T) {
	t.Parallel()
	raw := make([]byte, wantRawSize)
	// Periphery frames and frame CRCs do not count.
	raw[wantCoded-1] = 0xFF
	raw[wantCoded+208] = 0xFF
	raw[wantCoded] = 0x81
	raw[wantCoded+207] = 0x01
	raw[wantCoded+1726*210] = 0x10

	bitstream := &Cyclone4Bitstream{raw: raw}
	assert.Equal(t, Stats{
		SetBits:       4,
		NonZeroFrames: 2,
	}, bitstream.Stats())
}

// syntheticRaw builds an uncompressed-layout bitstream with valid CRCs and a header marked as
// compressed, so that compress only has to replace the payload.
func syntheticRaw() []byte {
	raw := make([]byte, wantRawSize)
	copy(raw, bytes.Repeat([]byte{0xFF}, 32))
	copy(raw[wantRawSize-59:], bytes.Repeat([]byte{0xFF}, 59))
	raw[32] = 0x6A
	for bit := range 32 {
		setOption(raw, 1, bit, 0x078C05FF>>bit)
	}

	random := rand.New(rand.NewSource(1)) //nolint:gosec // deterministic test data
	for index := range 1727 {
		frame := raw[wantCoded+210*index:]
		// Mostly empty, like a real design, with a mix of sparse and full bytes.
		for offset := range 208 {
			if random.Intn(4) == 0 {
				frame[offset] = byte(random.Intn(256))
			}
		}
		binary.LittleEndian.PutUint16(frame[208:], crc16(frame[:208], 0xFE54))
	}
	updateOptionsCRC(raw)
	return raw
}

// compress builds a compressed EP4CE6 file. When padNibble is set, it arranges the stream to need
// a padding nibble by making the payload's nibble count odd.
func compress(t *testing.T, raw []byte, padNibble bool) []byte {
	t.Helper()

	// The real stream's parity varies, so force the one this case needs.
	nibbles := encodeNibbles(raw[wantCoded:])
	if padNibble == (len(nibbles)%2 == 0) {
		nibbles = adjustParity(t, nibbles)
	}

	file := append(bytes.Clone(raw[:wantCoded]), packNibbles(nibbles)...)
	gap := 5
	if padNibble {
		gap = 7
	}
	setLengthField(file, uint32(4*len(file)-gap))
	updateOptionsCRC(file)
	return file
}

// adjustParity changes the nibble count by one without changing the output: a key for a pair of
// zero bytes with a key bit set and an explicit zero nibble decodes the same as a plain zero key.
func adjustParity(t *testing.T, nibbles []byte) []byte {
	t.Helper()

	for index := 0; index < len(nibbles); {
		key := nibbles[index]
		if key == 0 {
			return slices.Replace(nibbles, index, index+1, 1, 0)
		}
		index += 1 + bits.OnesCount8(key)
	}
	t.Fatal("no zero key found to adjust parity")
	return nil
}

// setLengthField stores the stream length in lane 2 from bit 16 on, and its top 7 bits in lane 3.
func setLengthField(data []byte, length uint32) {
	for bit := range 24 {
		setOption(data, 2, 16+bit, length>>bit)
	}

	for bit := range 7 {
		setOption(data, 3, bit, length>>(24+bit))
	}
}

// setOption sets bit of lane in the option bytes to the low bit of value.
func setOption(data []byte, lane, bit int, value uint32) {
	data[wantOptions+bit] &^= 1 << lane
	data[wantOptions+bit] |= byte(value&1) << lane
}

func updateOptionsCRC(data []byte) {
	binary.LittleEndian.PutUint16(data[wantOptionsCRC:], Cyclone4HeaderCRC(data[wantOptions:wantOptionsCRC]))
}
