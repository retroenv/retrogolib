package serial

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

// Check that the IOKit calls work on hosts with or without serial ports.
func TestListPorts(t *testing.T) {
	ports, err := ListPorts()
	assert.NoError(t, err)
	for _, port := range ports {
		assert.NotEqual(t, "", port.Name)
	}
}
