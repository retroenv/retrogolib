package fattime

import (
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
)

func TestDate(t *testing.T) {
	t.Parallel()

	for raw, expected := range map[uint16]time.Time{
		0x0021: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC),
		0x585d: time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC),
		0xff9f: time.Date(2107, 12, 31, 0, 0, 0, 0, time.UTC),
	} {
		date, ok := Date(raw)
		assert.True(t, ok, "date %#04x", raw)
		assert.Equal(t, expected, date)
	}

	// Month and day zero, 29 February 2023, and month 15.
	for _, raw := range []uint16{0, 0x565d, 0xffff} {
		_, ok := Date(raw)
		assert.False(t, ok, "date %#04x", raw)
	}
}

func TestClock(t *testing.T) {
	t.Parallel()

	for raw, expected := range map[uint16]time.Time{
		0x0000: {}, // Midnight is the zero time.
		0x8058: time.Date(1, 1, 1, 16, 2, 48, 0, time.UTC),
		0xbf7d: time.Date(1, 1, 1, 23, 59, 58, 0, time.UTC),
	} {
		clock, ok := Clock(raw)
		assert.True(t, ok, "clock %#04x", raw)
		assert.Equal(t, expected, clock)
	}

	// Second 60, minute 60 and hour 24.
	for _, raw := range []uint16{0x001e, 0x0780, 0xc000} {
		_, ok := Clock(raw)
		assert.False(t, ok, "clock %#04x", raw)
	}
}

func TestEncode(t *testing.T) {
	t.Parallel()

	// The location changes the UTC date. Encode must use the wall time.
	zone := time.FixedZone("test", -6*60*60)
	for _, test := range []struct {
		value time.Time
		date  uint16
		clock uint16
	}{
		{time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC), 0x0021, 0x0000},
		{time.Date(2024, 2, 29, 16, 2, 49, 999, time.UTC), 0x585d, 0x8058},
		{time.Date(2107, 12, 31, 23, 59, 59, 0, zone), 0xff9f, 0xbf7d},
	} {
		date, clock, ok := Encode(test.value)
		assert.True(t, ok, "value %v", test.value)
		assert.Equal(t, test.date, date)
		assert.Equal(t, test.clock, clock)
	}

	for _, year := range []int{1979, 2108} {
		_, _, ok := Encode(time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC))
		assert.False(t, ok, "year %d", year)
	}
}

// TestRoundTrip decodes each 16-bit value and encodes each valid result again.
func TestRoundTrip(t *testing.T) {
	t.Parallel()

	var dates, clocks int
	for value := range 1 << 16 {
		raw := uint16(value)

		if date, ok := Date(raw); ok {
			dates++
			encoded, _, ok := Encode(date)
			assert.True(t, ok, "date %#04x", raw)
			assert.Equal(t, raw, encoded)
		}

		if clock, ok := Clock(raw); ok {
			clocks++
			_, encoded, ok := Encode(clock.AddDate(firstYear-1, 0, 0))
			assert.True(t, ok, "clock %#04x", raw)
			assert.Equal(t, raw, encoded)
		}
	}

	assert.Equal(t, 46751, dates) // Days from 1980 to 2107. The year 2100 is not a leap year.
	assert.Equal(t, 24*60*30, clocks)
}
