package terminal

import (
	"bytes"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestProgressDisplay(t *testing.T) {
	var output bytes.Buffer
	display := NewProgress(&output)

	display.Report(1, 2, "Downloading", "bytes")
	display.Report(2, 2, "Downloading", "bytes")
	display.Finish()

	assert.Contains(t, output.String(), "[==========          ] 1/2 bytes Downloading\n")
	assert.Contains(t, output.String(), "[====================] 2/2 bytes Downloading\n")
}

// A second Finish call added an empty line after an interrupted transfer.
func TestFinishOnce(t *testing.T) {
	var output bytes.Buffer
	display := NewProgress(&output)
	display.terminal = true

	display.Report(1, 2, "Downloading", "bytes")
	display.Finish()
	display.Finish()

	assert.Equal(t, 1, bytes.Count(output.Bytes(), []byte("\n")))
}

// On a terminal, each report replaces the line. Reports that come too soon do not show.
func TestProgressOnTerminal(t *testing.T) {
	var output bytes.Buffer
	display := NewProgress(&output)
	display.terminal = true

	display.Report(0, 0, "No total", "bytes")
	display.Report(1024, 2048, "a\x1b", "bytes")
	display.Report(1025, 2048, "Too soon", "bytes")
	display.Report(2048, 2048, "a", "bytes")
	display.Finish()

	want := "\r\x1b[2K[==========          ] 1.00 KiB / 2.00 KiB a?" +
		"\r\x1b[2K[====================] 2.00 KiB / 2.00 KiB a\n"
	assert.Equal(t, want, output.String())
}
