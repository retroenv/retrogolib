package terminal

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestText(t *testing.T) {
	assert.Equal(t, "a\\b\\x1b\\n\\xff�", Text("a\\b\x1b\n\xff�"))
	assert.Equal(t, "a\nb?\tc\n", DisplayText("a\r\nb\x1b\tc"))
	assert.Equal(t, "", DisplayText(""))
	assert.Equal(t, "a\n", DisplayText("a\n"))
}

func TestPrintValue(t *testing.T) {
	var output bytes.Buffer
	fields := map[string]any{
		"a_b": []any{"x\n", json.Number("9007199254740993")},
		"z":   map[string]any{},
	}

	assert.NoError(t, PrintValue(&output, fields, true))
	assert.Equal(t, "a b:\n  - x\\n\n  - 9007199254740993\n  z:\n  (none)\n", output.String())

	reader, writer := io.Pipe()
	assert.NoError(t, reader.Close())
	assert.ErrorIs(t, PrintValue(writer, fields, false), io.ErrClosedPipe)
}

// The width came from the bytes of the key before the escape. An escaped label could be longer than
// this width, and a character outside ASCII added spaces. The width now comes from the label.
func TestPrintValueAlignsLabels(t *testing.T) {
	var output bytes.Buffer
	fields := map[string]any{
		"a":     1,
		"b\n":   2,
		"größe": 3,
	}

	assert.NoError(t, PrintValue(&output, fields, true))
	assert.Equal(t, "    a: 1\n  b\\n: 2\ngröße: 3\n", output.String())

	output.Reset()
	escaped := map[string]any{
		"\x1b": 2,
		"a":    1,
	}
	assert.NoError(t, PrintValue(&output, escaped, true))
	assert.Equal(t, "\\x1b: 2\n   a: 1\n", output.String())
}

func TestPrintValueNested(t *testing.T) {
	var output bytes.Buffer
	value := []any{
		map[string]any{
			"name": "a\x1b",
			"size": 2,
		},
		[]any{true, nil},
		[]any{},
	}

	assert.NoError(t, PrintValue(&output, value, false))
	assert.Equal(t, "-\n  name: a\\x1b\n  size: 2\n- - true\n- - <nil>\n- (none)\n", output.String())
}
