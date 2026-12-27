package cheat

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestParse(t *testing.T) {
	// GOSSIP and ZEXPYGLA are the examples of https://tuxnes.sourceforge.net/gamegenie.html. SXIOPO is
	// the example of https://www.nesdev.org/nesgg.txt. The high bit of its third letter is clear.
	for code, expected := range map[string]Code{
		"GOSSIP":     {Address: 0xd1dd, Value: 0x14},
		"SXIOPO":     {Address: 0x91d9, Value: 0xad},
		"zexpygla":   {Address: 0x94a7, Value: 0x02, Compare: new(byte(3))},
		"94A7:02":    {Address: 0x94a7, Value: 0x02},
		"$94a7:3:02": {Address: 0x94a7, Value: 0x02, Compare: new(byte(3))},
		"8000:0:FF":  {Address: 0x8000, Value: 0xff, Compare: new(byte(0))},

		// The high bit of letter six moves from the value to the compare byte in an eight-letter code.
		"AAAAAE":   {Address: 0x8000, Value: 0x08},
		"AAAAAEAA": {Address: 0x8000, Value: 0x00, Compare: new(byte(0x08))},
		"AAAAAAAE": {Address: 0x8000, Value: 0x08, Compare: new(byte(0))},
	} {
		result, err := Parse(code)
		assert.NoError(t, err, "code %q", code)
		assert.Equal(t, expected, result, "code %q", code)
	}
}

func TestParseErrors(t *testing.T) {
	for code, message := range map[string]string{
		"":               "six or eight letters",
		"GOSSI":          "six or eight letters",
		"GOSSIB":         "only the letters",
		"GOSSÄ":          "only the letters",
		"GO\u017f\u017f": "six or eight letters", // The long s has two bytes. ToUpper changes it to S.
		":00":            "from 8000 to FFFF",
		"10000:00":       "from 8000 to FFFF",
		"7FFF:00":        "from 8000 to FFFF",
		"8000:100":       "from 00 to FF",
		"8000:":          "from 00 to FF",
		"8000::FF":       "from 00 to FF",
		"8000:FF:":       "from 00 to FF",
		"8000:100:00":    "from 00 to FF",
		"8000:00:100":    "from 00 to FF",
		"8000:1:2:3":     "ADDRESS:COMPARE:VALUE",
		":::":            "ADDRESS:COMPARE:VALUE",
	} {
		result, err := Parse(code)
		assert.ErrorContains(t, err, message, "code %q", code)
		assert.Equal(t, Code{}, result, "code %q", code)
	}
}

func TestString(t *testing.T) {
	for text, want := range map[string]string{
		"GOSSIP":   "D1DD:14",
		"ZEXPYGLA": "94A7:03:02",
		"$ffff:0":  "FFFF:00",

		// The compare byte can be equal to the value. String must then show both bytes.
		"8000:05:05": "8000:05:05",
	} {
		code, err := Parse(text)
		assert.NoError(t, err, "code %q", text)
		assert.Equal(t, want, code.String(), "code %q", text)
	}
}
