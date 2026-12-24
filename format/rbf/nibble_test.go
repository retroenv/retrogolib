package rbf

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestNibbleReader(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		src        []byte
		dstLen     int
		want       []byte
		wantPadded bool
		wantErr    string
	}{
		// Keys and nibbles are read low nibble first, so 0x00 is two zero keys.
		{name: "all zero", src: []byte{0x00}, dstLen: 4, want: []byte{0, 0, 0, 0}},
		// Key 0xF, then nibbles B, A, D, C, F: output AB CD, with a trailing padding nibble.
		{
			name:       "all present",
			src:        []byte{0xBF, 0xDA, 0xFC},
			dstLen:     2,
			want:       []byte{0xAB, 0xCD},
			wantPadded: true,
		},
		// Key 0x2: only the first byte's high nibble (5). The second byte is zero.
		{name: "high nibble only", src: []byte{0x52}, dstLen: 2, want: []byte{0x50, 0x00}},
		// Key 0x4 then nibble 7: only the second byte's low nibble.
		{name: "second byte", src: []byte{0x74}, dstLen: 2, want: []byte{0x00, 0x07}},
		// The odd final byte: key 0xF supplies only two nibbles, as on the real postamble.
		{name: "odd tail", src: []byte{0xBF, 0xFA}, dstLen: 1, want: []byte{0xAB}, wantPadded: true},
		{name: "odd tail bad padding", src: []byte{0xFF, 0x00}, dstLen: 1, wantErr: "padding nibble"},
		{name: "no key", src: []byte{0x00}, dstLen: 5, wantErr: "reading key for output byte 4"},
		{name: "truncated first byte", src: []byte{0xBF}, dstLen: 2, wantErr: "reading output byte 0"},
		{name: "truncated second byte", src: []byte{0xBF, 0xDA}, dstLen: 2, wantErr: "reading output byte 1"},
		{name: "extra nibbles", src: []byte{0x00, 0x00}, dstLen: 2, wantErr: "3 unexpected nibbles"},
		{name: "bad padding", src: []byte{0x30}, dstLen: 2, wantErr: "padding nibble"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := make([]byte, tt.dstLen)
			reader := nibbleReader{data: tt.src}
			_, err := reader.decode(dst)
			var padded bool
			if err == nil {
				padded, err = reader.finish()
			}

			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.want, dst)
			assert.Equal(t, tt.wantPadded, padded)
		})
	}
}

// A Cyclone II stream has no known decoded size, so the reader uses the count of a stream that ends early.
func TestNibbleReaderCountsBytesBeforeTheEnd(t *testing.T) {
	t.Parallel()
	dst := make([]byte, 8)
	reader := nibbleReader{data: []byte{0xBF, 0xDA, 0x0C}}

	size, err := reader.decode(dst)
	assert.Error(t, err)
	assert.Equal(t, []byte{0xAB, 0xCD, 0x00, 0x00}, dst[:size])
}

// encodeNibbles is the inverse of nibbleReader.decode. It returns one nibble per byte.
func encodeNibbles(data []byte) []byte {
	var nibbles []byte
	for len(data) > 0 {
		pair := data[:min(2, len(data))]
		data = data[len(pair):]

		var key byte
		if len(pair) == 1 {
			key = 0x0C // The real encoder sets these on an odd final byte, with no nibble.
		}

		var values []byte
		for index, value := range pair {
			if low := value & 0x0F; low != 0 {
				key |= 1 << (2 * index)
				values = append(values, low)
			}
			if high := value >> 4; high != 0 {
				key |= 2 << (2 * index)
				values = append(values, high)
			}
		}
		nibbles = append(append(nibbles, key), values...)
	}

	return nibbles
}

// packNibbles stores nibbles as bytes, low nibble first. An odd count gets a padding nibble.
func packNibbles(nibbles []byte) []byte {
	if len(nibbles)%2 == 1 {
		nibbles = append(bytes.Clone(nibbles), 0x0F)
	}

	packed := make([]byte, 0, len(nibbles)/2)
	for index := 0; index < len(nibbles); index += 2 {
		packed = append(packed, nibbles[index]|nibbles[index+1]<<4)
	}

	return packed
}
