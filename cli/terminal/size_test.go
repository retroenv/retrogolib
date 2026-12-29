package terminal

import (
	"math"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
)

func TestSize(t *testing.T) {
	assert.Equal(t, "1 byte", Size(1))
	assert.Equal(t, "1023 bytes", Size(1023))
	assert.Equal(t, "1.00 KiB", Size(1024))
	assert.Equal(t, "1.00 GiB", Size(1<<30))

	// The rounded value must not reach 1024 of a unit.
	assert.Equal(t, "1023.99 KiB", Size(1<<20-10))
	assert.Equal(t, "1.00 MiB", Size(1<<20-1))
	assert.Equal(t, "1.00 GiB", Size(1<<30-1))
	assert.Equal(t, "8.00 EiB", Size(math.MaxInt64))
}

func TestTransferStats(t *testing.T) {
	assert.Equal(t, "0 bytes in 1s", TransferStats(0, time.Second))
	assert.Equal(t, "1 byte in <1ms", TransferStats(1, time.Microsecond))
	assert.Equal(t, "2.00 MiB in 2s, 1.00 MiB/s", TransferStats(2<<20, 2*time.Second))
}
