// Package fattime converts the packed date and time fields of FAT directory entries.
package fattime

import "time"

// The format stores the year as a 7-bit offset from the first year.
const (
	firstYear = 1980
	lastYear  = 2107
)

// Date returns the calendar date at midnight UTC. It rejects invalid dates.
//
// Bits 15 to 9 are the years since 1980, bits 8 to 5 the month and bits 4 to 0 the day.
func Date(raw uint16) (time.Time, bool) {
	year := firstYear + int(raw>>9)
	month := time.Month(raw >> 5 & 15)
	day := int(raw & 31)

	// time.Date changes an invalid date, such as 30 February, to a valid date.
	date := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if date.Year() != year || date.Month() != month || date.Day() != day {
		return time.Time{}, false
	}
	return date, true
}

// Clock returns the time of day on January 1, year 1 UTC. It rejects invalid times.
// Midnight is the zero [time.Time]. Thus use the second result, not [time.Time.IsZero],
// to find an invalid time.
//
// Bits 15 to 11 are the hour, bits 10 to 5 the minute and bits 4 to 0 the second divided by two.
func Clock(raw uint16) (time.Time, bool) {
	hour := int(raw >> 11)
	minute := int(raw >> 5 & 63)
	second := int(raw&31) * 2

	if hour >= 24 || minute >= 60 || second >= 60 {
		return time.Time{}, false
	}
	return time.Date(1, 1, 1, hour, minute, second, 0, time.UTC), true
}

// Encode returns the packed date and time of the wall time in the location of value.
// It rejects years that are not from 1980 to 2107. It rounds an odd second down,
// because the format stores the second divided by two.
func Encode(value time.Time) (date, clock uint16, ok bool) {
	year := value.Year()
	if year < firstYear || year > lastYear {
		return 0, 0, false
	}

	date = uint16((year-firstYear)<<9 | int(value.Month())<<5 | value.Day())
	clock = uint16(value.Hour()<<11 | value.Minute()<<5 | value.Second()/2)

	return date, clock, true
}
