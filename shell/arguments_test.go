package shell

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestCompletionSkipsUnsafeNames(t *testing.T) {
	for _, name := range []string{"--yes", "bad\x1b", "bad\n", "bad\xff", "one\u2028two"} {
		assert.Empty(t, AppendPath(nil, name, false, true))
	}
	assert.Len(t, AppendPath(nil, "--yes", false, false), 1)
}
