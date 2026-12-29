package terminal

import (
	"fmt"
	"math"
	"time"
)

const bytesPerKiB = 1024

// Size formats a count of bytes in binary units.
func Size(count int64) string {
	if count == 1 {
		return "1 byte"
	}
	if count < bytesPerKiB {
		return fmt.Sprintf("%d bytes", count)
	}

	// Each unit is 1024 times the previous unit.
	value := float64(count)
	for _, unit := range []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"} {
		value /= bytesPerKiB

		// Compare the rounded value, so that 1024.00 KiB becomes 1.00 MiB.
		rounded := math.Round(value*100) / 100
		if rounded < bytesPerKiB {
			return fmt.Sprintf("%.2f %s", rounded, unit)
		}
	}

	return fmt.Sprintf("%d bytes", count)
}

// TransferStats formats the size, the time and the rate of a transfer. The time is for the complete
// operation.
func TransferStats(count int64, elapsed time.Duration) string {
	text := Size(count)
	if elapsed <= 0 {
		return text
	}
	if elapsed < time.Millisecond {
		return text + " in <1ms"
	}

	text += " in " + elapsed.Round(time.Millisecond).String()
	if count > 0 {
		bytesPerSecond := float64(count) / elapsed.Seconds()
		text += ", " + Size(int64(bytesPerSecond+0.5)) + "/s"
	}

	return text
}
