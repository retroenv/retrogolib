package rtc

import (
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
)

func TestEncode(t *testing.T) {
	t.Parallel()

	// The UTC year is 2100. Encode must use the year in the local time zone.
	zone := time.FixedZone("test", -6*60*60)
	now := time.Date(2099, 12, 31, 23, 58, 59, 999_999_999, zone)

	encoded, err := Encode(now)
	assert.NoError(t, err)
	assert.Equal(t, BCD{0x99, 0x12, 0x31, 0x23, 0x58, 0x59}, encoded)

	for _, year := range []int{1999, 2100} {
		encoded, err := Encode(time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC))
		assert.ErrorContains(t, err, "2000 to 2099", "year %d", year)
		assert.Equal(t, BCD{}, encoded)
	}
}

func TestTime(t *testing.T) {
	t.Parallel()

	for data, expected := range map[BCD]time.Time{
		{0, 1, 1}:                            time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC),
		{0, 2, 0x29, 0x23, 0x59, 0x58}:       time.Date(2000, 2, 29, 23, 59, 58, 0, time.UTC),
		{0x99, 0x12, 0x31, 0x23, 0x59, 0x59}: time.Date(2099, 12, 31, 23, 59, 59, 0, time.UTC),
	} {
		decoded, err := data.Time()
		assert.NoError(t, err, "data %x", data)
		assert.Equal(t, expected, decoded)

		encoded, err := Encode(decoded)
		assert.NoError(t, err)
		assert.Equal(t, data, encoded)
	}
}

func TestTimeInvalidDigits(t *testing.T) {
	t.Parallel()

	for data, expected := range map[BCD]string{
		{0xa0, 1, 1}:          "BCD field 0: 0xa0",
		{0, 1, 1, 0, 0, 0x0f}: "BCD field 5: 0x0f",
	} {
		decoded, err := data.Time()
		assert.ErrorContains(t, err, expected)
		assert.Equal(t, time.Time{}, decoded)
	}
}

func TestTimeInvalidDateOrClock(t *testing.T) {
	t.Parallel()

	for _, data := range []BCD{
		{0x01, 2, 0x29},          // 2001 is not a leap year.
		{0, 0, 1},                // Month zero.
		{0, 0x13, 1},             // Month 13.
		{0, 1, 0},                // Day zero.
		{0, 4, 0x31},             // April has 30 days.
		{0, 1, 1, 0x24},          // Hour 24.
		{0, 1, 1, 0, 0x60},       // Minute 60.
		{0, 1, 1, 0, 0, 0x60},    // Second 60.
		{0x99, 0x12, 0x31, 0x24}, // The hour changes the year to 2100.
	} {
		decoded, err := data.Time()
		assert.ErrorContains(t, err, "date or time", "data %x", data)
		assert.Equal(t, time.Time{}, decoded)
	}
}
