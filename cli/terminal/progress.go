package terminal

import (
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	// reportInterval limits the number of updates of the display.
	reportInterval = 100 * time.Millisecond

	// barWidth is the number of characters in the progress bar.
	barWidth = 20
)

// Progress shows the status of a transfer.
type Progress struct {
	output   io.Writer
	terminal bool // The output is a terminal. Each report then replaces the previous line.

	active bool // The current line has no line break yet.
	last   time.Time
}

// NewProgress creates a progress display for the specified stream.
func NewProgress(w io.Writer) *Progress {
	return &Progress{
		output:   w,
		terminal: supportsEscapes(w),
	}
}

// Report updates the progress display. It ignores a report that comes too soon after the previous
// one, but it always shows the report of a complete transfer.
func (display *Progress) Report(done, total float64, message, unit string) {
	if total <= 0 {
		return
	}
	if done < total && time.Since(display.last) < reportInterval {
		return
	}
	display.last = time.Now()

	fraction := min(max(done/total, 0), 1)
	filled := int(barWidth * fraction)
	bar := strings.Repeat("=", filled) + strings.Repeat(" ", barWidth-filled)

	amount := fmt.Sprintf("%.0f/%.0f %s", done, total, unit)
	if unit == "bytes" && total >= bytesPerKiB {
		amount = Size(int64(done)) + " / " + Size(int64(total))
	}

	line := fmt.Sprintf("[%s] %s %s", bar, amount, strings.Map(SafeRune, message))

	// Go to the start of the line and clear it.
	if display.terminal {
		line = "\r\x1b[2K" + line
	}

	// On a terminal, the next report replaces this line, so only the last report ends it.
	display.active = display.terminal && done < total
	if !display.active {
		line += "\n"
	}

	_, _ = io.WriteString(display.output, line)
}

// Finish ends an active progress line. Use it after a transfer that stopped before its end.
func (display *Progress) Finish() {
	if display.active {
		display.active = false
		_, _ = fmt.Fprintln(display.output)
	}
}
