// Package rtc converts real-time clock data to and from wall time.
package rtc

import (
	"fmt"
	"time"
)

const (
	firstYear = 2000
	lastYear  = 2099
)

// BCD stores the year, month, day, hour, minute and second in packed BCD.
// The two year digits specify a year from 2000 to 2099.
type BCD [6]byte

// Time returns the wall time in UTC. It rejects invalid BCD digits, dates and times.
func (data BCD) Time() (time.Time, error) {
	var fields [len(data)]int

	for index, packed := range data {
		tens := packed >> 4
		ones := packed & 0x0f

		if tens > 9 || ones > 9 {
			return time.Time{}, fmt.Errorf("BCD field %d: 0x%02x", index, packed)
		}

		fields[index] = int(tens)*10 + int(ones)
	}

	value := time.Date(firstYear+fields[0], time.Month(fields[1]), fields[2],
		fields[3], fields[4], fields[5], 0, time.UTC)

	// time.Date adjusts invalid fields. Encode the result to detect any change.
	if encoded, err := Encode(value); err != nil || encoded != data {
		return time.Time{}, fmt.Errorf("date or time: %x", data)
	}
	return value, nil
}

// Encode stores the wall time in the location of now. It discards fractions of a second.
// The year must be from 2000 to 2099.
func Encode(now time.Time) (BCD, error) {
	year, month, day := now.Date()

	if year < firstYear || year > lastYear {
		return BCD{}, fmt.Errorf("year %d is not from %d to %d", year, firstYear, lastYear)
	}

	hour, minute, second := now.Clock()

	return BCD{
		decToBCD(year - firstYear),
		decToBCD(int(month)),
		decToBCD(day),
		decToBCD(hour),
		decToBCD(minute),
		decToBCD(second),
	}, nil
}

// decToBCD puts the two decimal digits of a value from 0 to 99 into the two halves of a byte.
func decToBCD(value int) byte {
	tens := value / 10
	ones := value % 10

	return byte(tens<<4 | ones)
}
